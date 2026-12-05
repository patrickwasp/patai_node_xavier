//go:build conformance

package api

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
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
	for _, c := range []struct{ id, secret string }{{"conformance", os.Getenv("OIDC_SECRET")}, {"conformance2", os.Getenv("OIDC_SECRET2")}} {
		cb := suite + "/test/a/patai/callback"
		r.s.OIDCTestClients = append(r.s.OIDCTestClients, idp.Client{ID: c.id, Title: "Conformance",
			SecretHash: idp.Hash(c.secret), RedirectURIs: []string{cb, cb + "?dummy1=lorem&dummy2=ipsum"},
			PostLogoutURIs: []string{suite + "/test/a/patai/post_logout_redirect"},
			Backchannel:    suite + "/test/a/patai/backchannel_logout"})
	}
	// The suite's own address has a certificate of its own making: its back-channel takes a logout token anyway.
	r.s.OIDCLogoutClient = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	r.claim()
	ada, _ := r.s.Store.PersonByUsername("ada")
	r.s.oidcTestSignIn = func(w http.ResponseWriter, req *http.Request) *Principal {
		token, err := r.s.startSession(w, req, ada, kindBrowser, "password", true, false)
		if err != nil {
			return nil
		}
		return r.s.sessionPrincipal(token, true)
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
