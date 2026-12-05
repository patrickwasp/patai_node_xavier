//go:build conformance

package api

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"html"
	"math/big"
	"net/http"
	"os"
	"testing"
	"time"

	idp "patai/console/internal/provider"
)

// TestServeForConformance serves the node's OpenID provider over TLS for the OpenID Foundation's conformance suite
// (scripts/oidc-conformance), until the suite is done: it's built only with -tags conformance. Its person is signed in
// at each app sign-in, as the node's page would, so the suite's browser needs no form. Its clients are the suite's,
// with the secrets the script passes, and their redirects at the suite's address.
func TestServeForConformance(t *testing.T) {
	host, suite := os.Getenv("OIDC_HOST"), os.Getenv("OIDC_SUITE")
	if host == "" || suite == "" {
		t.Skip("OIDC_HOST and OIDC_SUITE say where the node and the suite are")
	}
	r := newRig(t)
	r.s.Hostname = host // the console serves only its own names
	r.s.OIDCIssuer = "https://" + host + ":9443/_patai/oidc"
	r.s.OIDCKeyPath = r.dir + "/oidc-key.pem"
	for _, c := range []struct{ id, secret, auth string }{{"conformance", os.Getenv("OIDC_SECRET"), ""},
		{"conformance2", os.Getenv("OIDC_SECRET2"), ""}, {"conformance-post", os.Getenv("OIDC_SECRET3"), "post"}} {
		cb := suite + "/test/a/patai/callback"
		r.s.OIDCTestClients = append(r.s.OIDCTestClients, idp.Client{ID: c.id, Title: "Conformance", Auth: c.auth,
			SecretHash: idp.Hash(c.secret), RedirectURIs: []string{cb, cb + "?dummy1=lorem&dummy2=ipsum"},
			PostLogoutURIs: []string{suite + "/test/a/patai/post_logout_redirect"}})
		// Only the back-channel plan serves a logout token's address; the others count one as a failure.
		if os.Getenv("OIDC_BACKCHANNEL") == "1" {
			last := &r.s.OIDCTestClients[len(r.s.OIDCTestClients)-1]
			last.Backchannel = suite + "/test/a/patai/backchannel_logout"
		}
	}
	// The suite's own address has a certificate of its own making: its back-channel takes a logout token anyway.
	r.s.OIDCLogoutClient = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	r.claim()
	ada, _ := r.s.Store.PersonByUsername("ada")
	// Asked for the password again (prompt=login, max_age), a page that says so first, which the suite photographs, as
	// the node's sign-in page would be; its button signs in.
	r.s.oidcTestSignIn = func(w http.ResponseWriter, req *http.Request, fresh bool) (*Principal, bool) {
		if fresh && req.URL.Query().Get("again") != "1" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!doctype html><html><body><h1>Sign-in</h1><p>Sign in again to Conformance.</p>
<form method="get" action="%s"><input type="hidden" name="id" value="%s"><input type="hidden" name="again" value="1">
<button type="submit" class="login-submit">Sign in</button></form></body></html>`,
				html.EscapeString(req.URL.Path), html.EscapeString(req.URL.Query().Get("id")))
			return nil, true
		}
		token, err := r.s.startSession(w, req, ada, kindBrowser, "password", true, false)
		if err != nil {
			return nil, false
		}
		return r.s.sessionPrincipal(token, true), false
	}

	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	srv := &http.Server{Addr: ":9443", Handler: r.s.Handler(),
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}}
	go srv.ListenAndServeTLS("", "")
	t.Log("serving on :9443 as", r.s.OIDCIssuer)
	deadline := time.Now().Add(2 * time.Hour)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(r.dir + "/../done"); err == nil {
			break
		}
		if _, err := os.Stat("/tmp/oidc-done"); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	srv.Close()
}
