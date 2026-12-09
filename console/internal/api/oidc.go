package api

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"patai/console/internal/durable"
	idp "patai/console/internal/provider"
	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// The node as an OpenID provider for upstream apps (patai_docs notes/app-sign-in.md, 2). Its state is internal/provider's
// and the store's; this file adapts it to zitadel/oidc's op package, which serves the protocol, so another library would
// replace this file and nothing else.
//
// It's at /_patai/oidc/ at the node's own address, https://<name>.local/ on 443, with the node's one sign-in page
// (decisions 3 and 13): an app's own pages may run code patai didn't write, so the node's password is never typed on an
// app's origin for it. The issuer is the node's .local name there, which
// apps' containers reach by a hosts entry and trust by the node's certificate; a browser at another name is sent to the
// same paths at its own name.
//
// Tokens: an access token is a JWT the library signs, whose id the provider keeps in memory for 5 minutes; a refresh
// token is random, kept as its SHA-256 and tied to the node's session. Never the library's encrypted opaque tokens.
// Codes are the library's, kept here as their SHA-256 and good once. The signing key is RS256, which every app takes by
// default and Core requires, made on the node and left out of backups, so a restore makes a new one and every token
// signed before stops checking.

const (
	oidcPrefix  = "/_patai/oidc"
	oidcLogin   = oidcPrefix + "/login"
	idTokenLife = 5 * time.Minute
)

// oidcState is the provider and what it's built from, made at the first request.
type oidcState struct {
	once sync.Once
	p    *idp.Provider
	op   *op.Provider
	err  error

	keyMu sync.Mutex
	key   *rsa.PrivateKey

	namesMu sync.Mutex
	namesAt time.Time
	names   []string
}

// Issuer is the provider's issuer: the node's LAN name, at its own address.
func (s *Server) issuer() string {
	if s.OIDCIssuer != "" {
		return s.OIDCIssuer
	}
	return "https://" + s.Hostname + ".local" + oidcPrefix
}

// oidcProvider builds the provider once.
func (s *Server) oidcProvider() (*idp.Provider, *op.Provider, error) {
	st := &s.oidc
	st.once.Do(func() {
		st.p = idp.New(s.Store)
		s.oidcRemember(st.p)
		var crypto [32]byte
		rand.Read(crypto[:]) // codes are the library's, encrypted with it, and only good in memory anyway
		config := &op.Config{
			CryptoKey:                crypto,
			DefaultLogoutRedirectURI: oidcPrefix + "/signed-out",
			CodeMethodS256:           true,
			AuthMethodPost:           true,
			GrantTypeRefreshToken:    true,
			SupportedScopes:          []string{oidc.ScopeOpenID, oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopeOfflineAccess, "groups"},
			SupportedClaims: []string{"sub", "aud", "exp", "iat", "iss", "auth_time", "nonce", "sid", "name",
				"preferred_username", "email", "email_verified", "patai_role", "groups"},
			BackChannelLogoutSupported:        true,
			BackChannelLogoutSessionSupported: true,
		}
		// The library logs through slog's default logger, which QuietLibraryLog (liblog.go) keeps to error kinds.
		st.op, st.err = op.NewProvider(config, &oidcStorage{s: s}, op.StaticIssuer(s.issuer()))
	})
	return st.p, st.op, st.err
}

// oidcHandler is /_patai/oidc/ at the node's address: the node's sign-in hand-off, and the library's endpoints.
func (s *Server) oidcHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, o, err := s.oidcProvider()
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "oidc", "the node can't sign anyone in to apps now")
			return
		}
		if r.URL.Path == oidcLogin {
			s.oidcSignIn(w, r)
			return
		}
		// Who's signed in at this browser, for the end-session endpoint, which signs it out of the node.
		who := s.principal(r)
		if who != nil && who.Kind == "session" {
			confirmed := r.Method == http.MethodPost && sameOrigin(r) && r.PostFormValue("confirm") == "1"
			r = r.WithContext(context.WithValue(r.Context(), oidcPrincipal{}, oidcAt{who, r, confirmed}))
		}
		switch r.URL.Path {
		case oidcPrefix + "/signed-out":
			oidcPage(w, http.StatusOK, "Signed out", "Signed out.")
			return
		case oidcPrefix + "/end_session":
			s.oidcEndSession(w, r, o, who)
			return
		case oidcPrefix + "/oauth/token":
			// A token's answer is never cached, a refresh's included (RFC 6749, 5.1).
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Pragma", "no-cache")
		case oidcPrefix + "/authorize":
			s.oidcCheckRequest(r)
		case oidcPrefix + "/.well-known/openid-configuration":
			s.oidcDiscovery(w, r, o)
			return
		}
		http.StripPrefix(oidcPrefix, o).ServeHTTP(w, r)
	})
}

type oidcPrincipal struct{}

// oidcAt is who's signed in at this browser, and the request, for the trail's address and device. confirmed is a
// sign-out the person asked for on the node's own page, with no app's word for who it is.
type oidcAt struct {
	who       *Principal
	r         *http.Request
	confirmed bool
}

// oidcEndSession is an app's sign-out (RP-initiated logout). With the app's ID token as the hint, it signs the browser
// out at once. With none, the person says so on the node's page, whose form posts here from this origin: a page
// elsewhere can't, as the node's cookie doesn't go with another site's post. A request the library refuses gets a page
// of the node's rather than its JSON.
func (s *Server) oidcEndSession(w http.ResponseWriter, r *http.Request, o http.Handler, who *Principal) {
	if r.Method == http.MethodGet && r.URL.Query().Get("id_token_hint") == "" && who != nil && who.Kind == "session" {
		setPageHeaders(w)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var fields strings.Builder
		for k, vs := range r.URL.Query() {
			for _, v := range vs {
				fmt.Fprintf(&fields, `<input type="hidden" name="%s" value="%s">`, html.EscapeString(k), html.EscapeString(v))
			}
		}
		fmt.Fprintf(w, oidcConfirmPage, html.EscapeString(s.Hostname), oidcPrefix+"/end_session", fields.String(),
			html.EscapeString(s.Hostname))
		return
	}
	rec := httptest.NewRecorder()
	http.StripPrefix(oidcPrefix, o).ServeHTTP(rec, r)
	if rec.Code >= 400 {
		oidcPage(w, rec.Code, "Not possible", "Not possible: the app's sign-out request isn't one this node takes.")
		return
	}
	for k, v := range rec.Header() {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.Code)
	w.Write(rec.Body.Bytes())
}

const oidcConfirmPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Sign out</title>
<style>body{font:16px/1.5 system-ui,sans-serif;margin:0;display:grid;place-items:center;min-height:100vh;background:#fafafa;color:#171717}
@media (prefers-color-scheme:dark){body{background:#0a0a0a;color:#ededed}}main{text-align:center;padding:16px}button{font:inherit;padding:8px 20px}</style></head>
<body><main><p>Sign out of %s?</p><form method="post" action="%s">%s<input type="hidden" name="confirm" value="1">
<button type="submit" autofocus>Sign out</button></form><p><a href="/">Stay signed in to %s</a></p></main></body></html>`

// oidcCheckRequest puts an app's sign-in the library will refuse in the trail first: an unknown client or a redirect it
// didn't register. Never the redirect itself, which can carry anything.
func (s *Server) oidcCheckRequest(r *http.Request) {
	q := r.URL.Query()
	why, app := "", ""
	if c, ok := s.oidcClient(r.Context(), q.Get("client_id")); !ok {
		why = "unknown client"
	} else if app = c.ID; !slices.Contains(c.RedirectURIs, q.Get("redirect_uri")) {
		why = "bad redirect"
	}
	if why == "" {
		return
	}
	a := s.accountEntry(r)
	a.Action, a.Target, a.App, a.Result = "refused", "GET /authorize", app, why
	if who := s.principal(r); who != nil && who.Kind == "session" {
		a.Actor, a.Person, a.Device, a.Session = who.Actor(), who.UID, who.Device, store.ShortID(who.Session)
	}
	s.Store.AddAudit(a)
}

// oidcDiscovery is the library's discovery with only what the node does: the code flow and refresh tokens. The
// library would also offer the implicit flow and its response types, which every client here refuses.
func (s *Server) oidcDiscovery(w http.ResponseWriter, r *http.Request, o http.Handler) {
	rec := httptest.NewRecorder()
	http.StripPrefix(oidcPrefix, o).ServeHTTP(rec, r)
	var doc map[string]any
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &doc) != nil {
		w.WriteHeader(rec.Code)
		w.Write(rec.Body.Bytes())
		return
	}
	doc["response_types_supported"] = []string{string(oidc.ResponseTypeCode)}
	doc["grant_types_supported"] = []oidc.GrantType{oidc.GrantTypeCode, oidc.GrantTypeRefreshToken}
	doc["response_modes_supported"] = []string{"query"}
	for k, v := range rec.Header() {
		if k != "Content-Length" {
			w.Header()[k] = v
		}
	}
	writeJSON(w, http.StatusOK, doc)
}

// oidcSignIn is where an app's sign-in comes once the library has checked it: the node's session at this name signs it
// in, or the node's one sign-in page first, "to continue to" the app.
func (s *Server) oidcSignIn(w http.ResponseWriter, r *http.Request) {
	p, o, _ := s.oidcProvider()
	id := r.URL.Query().Get("id")
	req, err := p.Request(id)
	if err != nil {
		oidcPage(w, http.StatusBadRequest, "Sign-in expired", "That sign-in has expired. Go back to the app and try again.")
		return
	}
	client, ok := s.oidcClient(r.Context(), req.ClientID)
	if !ok {
		oidcPage(w, http.StatusBadRequest, "Not possible", "That app can't sign in here.")
		return
	}
	who := s.principal(r)
	signedIn := who != nil && who.Kind == "session" && who.SessionKind == kindBrowser && !who.MustChange
	var started time.Time
	if signedIn {
		started, _ = s.Store.SessionStarted(who.SessionID)
	}
	// prompt=login and max_age want a password typed since: a sign-in this request didn't see doesn't do.
	// Only a session there is can be too old: signed out, the sign-in to come is fresh anyway.
	fresh := signedIn && (slices.Contains(req.Prompt, oidc.PromptLogin) && started.Before(req.Created) ||
		req.MaxAge != nil && time.Since(started) > time.Duration(*req.MaxAge)*time.Second)
	if (!signedIn || fresh) && slices.Contains(req.Prompt, oidc.PromptNone) {
		op.AuthRequestError(w, r, oidcRequest{req}, oidc.ErrLoginRequired(), o)
		return
	}
	// The conformance harness (oidc_conformance_test.go) signs its person in here, as the node's page would: never set
	// otherwise.
	if (!signedIn || fresh) && s.oidcTestSignIn != nil {
		next, done := s.oidcTestSignIn(w, r, fresh)
		if done {
			return
		}
		if next != nil {
			who, signedIn, fresh = next, true, false
			started, _ = s.Store.SessionStarted(who.SessionID)
		}
	}
	if !signedIn || fresh {
		next := oidcLogin + "?id=" + url.QueryEscape(id)
		page := "/_patai/sign-in/?app=" + url.QueryEscape(req.ClientID) + "&next=" + url.QueryEscape(next)
		if fresh && signedIn {
			page += "&again=1"
		}
		http.Redirect(w, r, page, http.StatusSeeOther)
		return
	}
	if !who.hasApp(req.ClientID) {
		// The person learns why; the app hears access_denied when they go back to it.
		s.refused(r, who, req.ClientID, "no app")
		back, _ := url.Parse(req.RedirectURI)
		q := back.Query()
		q.Set("error", "access_denied")
		if req.State != "" {
			q.Set("state", req.State)
		}
		back.RawQuery = q.Encode()
		p.Forget(id)
		setPageHeaders(w)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprintf(w, oidcNoAppPage, html.EscapeString(client.Title), html.EscapeString(client.Title),
			html.EscapeString(back.String()), html.EscapeString(client.Title))
		return
	}
	person := idp.Person{UserID: who.UserID, UID: who.UID, Username: who.Name, Name: who.Display, Role: who.Role}
	if err := p.SignedIn(id, person, who.SessionID, store.ShortID(who.Session), started); err != nil {
		oidcPage(w, http.StatusBadRequest, "Sign-in expired", "That sign-in has expired. Go back to the app and try again.")
		return
	}
	a := s.accountEntry(r)
	a.Actor, a.Person, a.Action, a.Target, a.Device, a.Session, a.App, a.Result = who.Actor(), who.UID, "sign-in", "app",
		who.Device, store.ShortID(who.Session), req.ClientID, "ok"
	s.Store.AddAudit(a)
	s.signins.touch(who.Session, req.ClientID)
	http.Redirect(w, r, oidcPrefix+"/authorize/callback?id="+url.QueryEscape(id), http.StatusSeeOther)
}

// oidcNoAppPage says someone doesn't have the app, with the way back to it, which tells it access_denied.
const oidcNoAppPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title>
<style>body{font:16px/1.5 system-ui,sans-serif;margin:0;display:grid;place-items:center;min-height:100vh;background:#fafafa;color:#171717}
@media (prefers-color-scheme:dark){body{background:#0a0a0a;color:#ededed}a{color:#ededed}}main{text-align:center;padding:16px}a{color:#171717}</style></head>
<body><main><p>You don't have %s.</p><p><a href="%s">Back to %s</a></p><p><a href="/_patai/sign-in/?switch=1">Sign in as someone else</a></p></main></body></html>`

// oidcPage is a page of the node's for what can't go back to the app.
func oidcPage(w http.ResponseWriter, status int, title, text string) {
	setPageHeaders(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title>
<style>body{font:16px/1.5 system-ui,sans-serif;margin:0;display:grid;place-items:center;min-height:100vh;background:#fafafa;color:#171717}
@media (prefers-color-scheme:dark){body{background:#0a0a0a;color:#ededed}}main{text-align:center;padding:16px}</style></head>
<body><main><p>%s</p></main></body></html>`, html.EscapeString(title), html.EscapeString(text))
}

// oidcClients are the apps that sign in with the node, made from their manifests, and any a test adds.
func (s *Server) oidcClients(ctx context.Context) map[string]idp.Client {
	clients := map[string]idp.Client{}
	for _, c := range s.OIDCTestClients {
		clients[c.ID] = c
	}
	v, err := s.view(ctx)
	if err != nil {
		return clients
	}
	hashes := v.oidc
	names := s.oidcNames(ctx)
	for _, app := range workloads.ReadApps(s.AppsPath) {
		// An app is a client while it's installed and on, as its pages are: one the release has but the owner hasn't
		// turned on signs nobody in.
		if app.People == nil || app.People.SignIn != workloads.SignInOIDC || app.People.OIDC == nil || app.UI == nil ||
			!v.ui[app.UI.Port] {
			continue
		}
		m := app.People.OIDC
		c := idp.Client{ID: app.Name, Title: app.Title, Public: m.Public, SecretHash: hashes[app.Name], Auth: m.Auth,
			Roles: m.Roles}
		at := func(paths []string) []string {
			var uris []string
			for _, path := range paths {
				if !strings.HasPrefix(path, "/") {
					uris = append(uris, path) // a phone app's own scheme
					continue
				}
				for _, name := range names {
					uris = append(uris, originAt(name, app.UI.Port)+path)
				}
			}
			return uris
		}
		c.RedirectURIs, c.PostLogoutURIs = at(m.Redirects), at(m.PostLogout)
		if m.Backchannel != "" {
			if target, _ := serviceAddress(s.RecipesPath, app.UI.Service); target != nil {
				c.Backchannel = target.String() + m.Backchannel
			}
		}
		clients[c.ID] = c
	}
	return clients
}

func (s *Server) oidcClient(ctx context.Context, id string) (idp.Client, bool) {
	c, ok := s.oidcClients(ctx)[id]
	return c, ok
}

// originAt is an https origin at a name or address and a port, with no port for 443 and IPv6 in brackets.
func originAt(name string, port int) string {
	host := name
	if ip := net.ParseIP(name); ip != nil && ip.To4() == nil {
		host = "[" + name + "]"
	}
	if port != 443 {
		host += ":" + strconv.Itoa(port)
	}
	return "https://" + host
}

// oidcNames are the node's names and addresses, which an app's redirects are allowed at, kept for a minute.
func (s *Server) oidcNames(ctx context.Context) []string {
	st := &s.oidc
	st.namesMu.Lock()
	defer st.namesMu.Unlock()
	if st.names != nil && time.Since(st.namesAt) < time.Minute {
		return st.names
	}
	names := []string{s.Hostname + ".local"}
	if info, err := s.nodeDetails(ctx); err == nil {
		names = info.Addresses
	}
	st.names, st.namesAt = names, time.Now()
	return names
}

// oidcKey is the provider's signing key, RSA 2048, made on the node and kept 0600 in /persist/console. Backups leave it
// out, so a restore makes a new one.
func (s *Server) oidcKey() (*rsa.PrivateKey, error) {
	st := &s.oidc
	st.keyMu.Lock()
	defer st.keyMu.Unlock()
	if st.key != nil {
		return st.key, nil
	}
	if s.OIDCKeyPath == "" {
		return nil, errors.New("no key file")
	}
	if data, err := os.ReadFile(s.OIDCKeyPath); err == nil {
		block, _ := pem.Decode(data)
		if block == nil {
			return nil, errors.New("the provider's key isn't PEM")
		}
		key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		st.key = key
		return key, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := durable.Write(s.OIDCKeyPath, data, 0o600); err != nil {
		return nil, err
	}
	st.key = key
	return key, nil
}

func keyID(key *rsa.PublicKey) string {
	sum := sha256.Sum256(x509.MarshalPKCS1PublicKey(key))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}

// oidcEndPerson ends someone's tokens for one app, or every app: the app was taken away, or they were removed.
func (s *Server) oidcEndPerson(userID int64, app string) {
	if p, _, err := s.oidcProvider(); err == nil {
		p.EndPerson(userID, app)
	}
	s.Store.DeleteRefreshFor(userID, app)
	if person, err := s.Store.PersonByID(userID); err == nil {
		s.oidcEverywhere(person.UID, true, app)
	}
}

// oidcEndSessions drops what's in memory for sessions that ended: their refresh tokens went with them.
func (s *Server) oidcEndSessions(ids ...int64) {
	if p, _, err := s.oidcProvider(); err == nil {
		p.EndSessions(ids...)
	}
}

// The library's view of a client.

type oidcAppClient struct {
	c idp.Client
}

func (c oidcAppClient) GetID() string                    { return c.c.ID }
func (c oidcAppClient) RedirectURIs() []string           { return c.c.RedirectURIs }
func (c oidcAppClient) PostLogoutRedirectURIs() []string { return c.c.PostLogoutURIs }
func (c oidcAppClient) ApplicationType() op.ApplicationType {
	for _, uri := range c.c.RedirectURIs {
		if !strings.HasPrefix(uri, "https://") {
			return op.ApplicationTypeNative
		}
	}
	return op.ApplicationTypeWeb
}
func (c oidcAppClient) AuthMethod() oidc.AuthMethod {
	if c.c.Public {
		return oidc.AuthMethodNone
	}
	if c.c.Auth == "post" {
		return oidc.AuthMethodPost
	}
	return oidc.AuthMethodBasic
}
func (c oidcAppClient) ResponseTypes() []oidc.ResponseType {
	return []oidc.ResponseType{oidc.ResponseTypeCode}
}
func (c oidcAppClient) GrantTypes() []oidc.GrantType {
	return []oidc.GrantType{oidc.GrantTypeCode, oidc.GrantTypeRefreshToken}
}
func (c oidcAppClient) LoginURL(id string) string           { return oidcLogin + "?id=" + url.QueryEscape(id) }
func (c oidcAppClient) AccessTokenType() op.AccessTokenType { return op.AccessTokenTypeJWT }
func (c oidcAppClient) IDTokenLifetime() time.Duration      { return idTokenLife }
func (c oidcAppClient) DevMode() bool                       { return false }
func (c oidcAppClient) RestrictAdditionalIdTokenScopes() func([]string) []string {
	return func(scopes []string) []string { return scopes }
}
func (c oidcAppClient) RestrictAdditionalAccessTokenScopes() func([]string) []string {
	return func(scopes []string) []string { return scopes }
}
func (c oidcAppClient) IsScopeAllowed(scope string) bool     { return scope == "groups" }
func (c oidcAppClient) IDTokenUserinfoClaimsAssertion() bool { return true }
func (c oidcAppClient) ClockSkew() time.Duration             { return 0 }

// The library's view of a sign-in request.

type oidcRequest struct{ r *idp.Request }

func (a oidcRequest) GetID() string                      { return a.r.ID }
func (a oidcRequest) GetACR() string                     { return "" }
func (a oidcRequest) GetAMR() []string                   { return []string{"pwd"} }
func (a oidcRequest) GetAudience() []string              { return []string{a.r.ClientID} }
func (a oidcRequest) GetAuthTime() time.Time             { return a.r.AuthTime }
func (a oidcRequest) GetClientID() string                { return a.r.ClientID }
func (a oidcRequest) GetNonce() string                   { return a.r.Nonce }
func (a oidcRequest) GetRedirectURI() string             { return a.r.RedirectURI }
func (a oidcRequest) GetScopes() []string                { return a.r.Scopes }
func (a oidcRequest) GetState() string                   { return a.r.State }
func (a oidcRequest) Done() bool                         { return a.r.Done() }
func (a oidcRequest) GetResponseType() oidc.ResponseType { return oidc.ResponseType(a.r.ResponseType) }
func (a oidcRequest) GetResponseMode() oidc.ResponseMode { return oidc.ResponseMode(a.r.ResponseMode) }
func (a oidcRequest) GetSubject() string {
	if a.r.Person == nil {
		return ""
	}
	return a.r.Person.UID
}
func (a oidcRequest) GetCodeChallenge() *oidc.CodeChallenge {
	if a.r.CodeChallenge == "" {
		return nil
	}
	return &oidc.CodeChallenge{Challenge: a.r.CodeChallenge, Method: oidc.CodeChallengeMethod(a.r.CodeMethod)}
}

// The sid of the node's session, for back-channel logout.
func (a oidcRequest) GetSessionID() string { return a.r.SID }

// The library's view of a refresh.

type oidcRefresh struct {
	g      idp.Grant
	person store.Person
	scopes []string
}

func (f *oidcRefresh) GetAMR() []string                 { return []string{"pwd"} }
func (f *oidcRefresh) GetAudience() []string            { return []string{f.g.ClientID} }
func (f *oidcRefresh) GetAuthTime() time.Time           { return f.g.AuthTime }
func (f *oidcRefresh) GetClientID() string              { return f.g.ClientID }
func (f *oidcRefresh) GetScopes() []string              { return f.scopes }
func (f *oidcRefresh) GetSubject() string               { return f.person.UID }
func (f *oidcRefresh) SetCurrentScopes(scopes []string) { f.scopes = scopes }

type oidcSigningKey struct{ key *rsa.PrivateKey }

func (k oidcSigningKey) SignatureAlgorithm() jose.SignatureAlgorithm { return jose.RS256 }
func (k oidcSigningKey) Key() any                                    { return k.key }
func (k oidcSigningKey) ID() string                                  { return keyID(&k.key.PublicKey) }

type oidcPublicKey struct{ key *rsa.PublicKey }

func (k oidcPublicKey) ID() string                         { return keyID(k.key) }
func (k oidcPublicKey) Algorithm() jose.SignatureAlgorithm { return jose.RS256 }
func (k oidcPublicKey) Use() string                        { return "sig" }
func (k oidcPublicKey) Key() any                           { return k.key }

// oidcStorage is op.Storage on the provider and the node's people.
type oidcStorage struct{ s *Server }

func (o *oidcStorage) p() *idp.Provider {
	p, _, _ := o.s.oidcProvider()
	return p
}

func (o *oidcStorage) CreateAuthRequest(ctx context.Context, req *oidc.AuthRequest, _ string) (op.AuthRequest, error) {
	c, ok := o.s.oidcClient(ctx, req.ClientID)
	if !ok {
		return nil, oidc.ErrInvalidClient()
	}
	// A public client is held to its request by PKCE alone, so it's refused here rather than at the code's trade.
	if c.Public && req.CodeChallenge == "" {
		return nil, oidc.ErrInvalidRequest().WithDescription("PKCE required")
	}
	if req.CodeChallenge != "" && req.CodeChallengeMethod != oidc.CodeChallengeMethodS256 {
		return nil, oidc.ErrInvalidRequest().WithDescription("code_challenge_method has to be S256")
	}
	r, err := o.p().Start(idp.Request{ClientID: req.ClientID, RedirectURI: req.RedirectURI, State: req.State,
		Nonce: req.Nonce, ResponseType: string(req.ResponseType), ResponseMode: string(req.ResponseMode),
		Scopes: []string(req.Scopes), CodeChallenge: req.CodeChallenge, CodeMethod: string(req.CodeChallengeMethod),
		Prompt: []string(req.Prompt), MaxAge: req.MaxAge})
	if err != nil {
		return nil, oidc.ErrServerError().WithDescription("too many sign-ins waiting")
	}
	return oidcRequest{r}, nil
}

func (o *oidcStorage) AuthRequestByID(_ context.Context, id string) (op.AuthRequest, error) {
	r, err := o.p().Request(id)
	if err != nil {
		return nil, err
	}
	return oidcRequest{r}, nil
}

func (o *oidcStorage) AuthRequestByCode(_ context.Context, code string) (op.AuthRequest, error) {
	r, err := o.p().ByCode(code)
	if err != nil {
		return nil, err
	}
	return oidcRequest{r}, nil
}

func (o *oidcStorage) SaveAuthCode(_ context.Context, id, code string) error {
	return o.p().SaveCode(id, code)
}

func (o *oidcStorage) DeleteAuthRequest(_ context.Context, id string) error {
	o.p().Forget(id)
	return nil
}

// grantOf is who a token request is for, on which session: a sign-in's or a refresh's.
func grantOf(req op.TokenRequest) (idp.Grant, idp.Person, bool) {
	switch r := req.(type) {
	case oidcRequest:
		if r.r.Person == nil {
			return idp.Grant{}, idp.Person{}, false
		}
		return idp.Grant{ClientID: r.r.ClientID, UserID: r.r.Person.UserID, SessionID: r.r.SessionID,
			Scopes: r.r.Scopes, AuthTime: r.r.AuthTime}, *r.r.Person, true
	case *oidcRefresh:
		g := r.g
		g.Scopes = r.scopes
		return g, idp.Person{UserID: r.person.ID, UID: r.person.UID, Username: r.person.Username,
			Name: r.person.Name, Role: r.person.Role}, true
	}
	return idp.Grant{}, idp.Person{}, false
}

func (o *oidcStorage) CreateAccessToken(_ context.Context, req op.TokenRequest) (string, time.Time, error) {
	g, person, ok := grantOf(req)
	if !ok {
		return "", time.Time{}, oidc.ErrInvalidGrant()
	}
	id, exp := o.p().IssueAccess(idp.Access{ClientID: g.ClientID, Person: person, SessionID: g.SessionID,
		Scopes: g.Scopes, AuthTime: g.AuthTime})
	if r, ok := req.(oidcRequest); ok {
		o.p().Traded(r.r.ID, id, "")
	}
	return id, exp, nil
}

func (o *oidcStorage) CreateAccessAndRefreshTokens(ctx context.Context, req op.TokenRequest, _ string) (string, string, time.Time, error) {
	id, exp, err := o.CreateAccessToken(ctx, req)
	if err != nil {
		return "", "", time.Time{}, err
	}
	g, _, _ := grantOf(req)
	refresh, chain, err := o.p().IssueRefresh(g)
	if err != nil {
		return "", "", time.Time{}, err
	}
	if r, ok := req.(oidcRequest); ok {
		o.p().Traded(r.r.ID, "", chain)
	}
	return id, refresh, exp, nil
}

func (o *oidcStorage) TokenRequestByRefreshToken(_ context.Context, token string) (op.RefreshTokenRequest, error) {
	g, err := o.p().Refresh(token)
	if err != nil {
		return nil, oidc.ErrInvalidGrant().WithDescription("that refresh token isn't good")
	}
	person, err := o.s.Store.PersonByID(g.UserID)
	if err != nil || !o.s.Store.SessionAlive(g.SessionID) || !personHasApp(person, g.ClientID) {
		o.p().RevokeRefresh(token)
		return nil, oidc.ErrInvalidGrant().WithDescription("that sign-in has ended")
	}
	return &oidcRefresh{g: g, person: person, scopes: g.Scopes}, nil
}

func personHasApp(p store.Person, app string) bool {
	return p.Role == store.RoleOwner || slices.Contains(p.Apps, app)
}

// TerminateSession is an app's sign-out (RP-initiated logout): it signs this browser out of the node at this name, so
// out of every app here, as Sign out anywhere does (decision 6).
func (o *oidcStorage) TerminateSession(ctx context.Context, userID, clientID string) error {
	at, _ := ctx.Value(oidcPrincipal{}).(oidcAt)
	who := at.who
	if who == nil || who.UID != userID && !(userID == "" && at.confirmed) {
		return nil
	}
	// As the sign-in's entry: the app, the device, the address and the way in (privacy audit, gap 82).
	a := o.s.accountEntry(at.r)
	a.Actor, a.Person, a.Action, a.Target, a.Device, a.Session, a.App, a.Result = who.Actor(), who.UID, "sign-out",
		"app", who.Device, store.ShortID(who.Session), clientID, "ok"
	if o.s.Store.EndSession(who.Session, a) == nil {
		o.s.signins.ended(who.Session)
		o.s.oidcEndSessions(who.SessionID)
	}
	return nil
}

func (o *oidcStorage) RevokeToken(_ context.Context, token, userID, clientID string) *oidc.Error {
	if userID != "" {
		if a, err := o.p().AccessByID(token); err == nil && a.ClientID == clientID {
			o.p().RevokeAccess(token)
		}
		return nil
	}
	if g, err := o.p().RefreshGrant(token); err == nil && g.ClientID == clientID {
		o.p().RevokeRefresh(token)
	}
	return nil
}

func (o *oidcStorage) GetRefreshTokenInfo(_ context.Context, clientID, token string) (string, string, error) {
	g, err := o.p().RefreshGrant(token)
	if err != nil || g.ClientID != clientID {
		return "", "", op.ErrInvalidRefreshToken
	}
	person, err := o.s.Store.PersonByID(g.UserID)
	if err != nil {
		return "", "", op.ErrInvalidRefreshToken
	}
	return person.UID, idp.Hash(token), nil
}

func (o *oidcStorage) SigningKey(context.Context) (op.SigningKey, error) {
	key, err := o.s.oidcKey()
	if err != nil {
		return nil, err
	}
	return oidcSigningKey{key}, nil
}

func (o *oidcStorage) SignatureAlgorithms(context.Context) ([]jose.SignatureAlgorithm, error) {
	return []jose.SignatureAlgorithm{jose.RS256}, nil
}

func (o *oidcStorage) KeySet(context.Context) ([]op.Key, error) {
	key, err := o.s.oidcKey()
	if err != nil {
		return nil, err
	}
	return []op.Key{oidcPublicKey{&key.PublicKey}}, nil
}

func (o *oidcStorage) GetClientByClientID(ctx context.Context, id string) (op.Client, error) {
	c, ok := o.s.oidcClient(ctx, id)
	if !ok {
		return nil, oidc.ErrInvalidClient().WithDescription("no such app")
	}
	return oidcAppClient{c}, nil
}

func (o *oidcStorage) AuthorizeClientIDSecret(ctx context.Context, id, secret string) error {
	c, ok := o.s.oidcClient(ctx, id)
	if !ok || c.Public || c.SecretHash == "" ||
		subtle.ConstantTimeCompare([]byte(idp.Hash(secret)), []byte(c.SecretHash)) != 1 {
		return oidc.ErrInvalidClient().WithDescription("wrong client or secret")
	}
	return nil
}

func (o *oidcStorage) SetUserinfoFromScopes(context.Context, *oidc.UserInfo, string, string, []string) error {
	return nil
}

func (o *oidcStorage) SetUserinfoFromRequest(ctx context.Context, info *oidc.UserInfo, req op.IDTokenRequest, scopes []string) error {
	person, err := o.s.Store.PersonByUID(req.GetSubject())
	if err != nil {
		return err
	}
	o.userinfo(ctx, info, person, req.GetClientID(), scopes)
	// The node's session, by its sid, in the ID token, so an app can match a logout token to its own session
	// (Back-Channel Logout 1.0, 2.1). The library writes none.
	switch r := req.(type) {
	case oidcRequest:
		info.AppendClaims("sid", r.r.SID)
	case *oidcRefresh:
		if sid, err := o.s.Store.SessionSID(r.g.SessionID); err == nil {
			info.AppendClaims("sid", sid)
		}
	}
	return nil
}

func (o *oidcStorage) SetUserinfoFromToken(ctx context.Context, info *oidc.UserInfo, tokenID, subject, _ string) error {
	a, err := o.p().AccessByID(tokenID)
	if err != nil || a.Person.UID != subject || !o.s.Store.SessionAlive(a.SessionID) {
		return oidc.ErrAccessDenied().WithDescription("that token isn't good")
	}
	person, err := o.s.Store.PersonByID(a.Person.UserID)
	if err != nil || !personHasApp(person, a.ClientID) {
		return oidc.ErrAccessDenied().WithDescription("that token isn't good")
	}
	o.userinfo(ctx, info, person, a.ClientID, a.Scopes)
	return nil
}

// userinfo is what an app learns of a person (notes/app-sign-in.md, Security): their id, username, name and role, a
// made-up email where it asks for one, and its own role claims. Never their devices, addresses or other apps.
func (o *oidcStorage) userinfo(ctx context.Context, info *oidc.UserInfo, p store.Person, clientID string, scopes []string) {
	info.Subject = p.UID
	if slices.Contains(scopes, oidc.ScopeProfile) {
		info.Name, info.PreferredUsername = p.Name, p.Username
		info.AppendClaims("patai_role", p.Role)
	}
	if slices.Contains(scopes, oidc.ScopeEmail) {
		info.Email, info.EmailVerified = p.Username+"@"+o.s.Hostname+".invalid", oidc.Bool(true)
	}
	c, _ := o.s.oidcClient(ctx, clientID)
	for claim, byRole := range c.Roles {
		value, ok := byRole[p.Role]
		if !ok {
			continue
		}
		if claim == "groups" {
			info.AppendClaims(claim, []string{value})
		} else {
			info.AppendClaims(claim, value)
		}
	}
}

func (o *oidcStorage) SetIntrospectionFromToken(_ context.Context, intro *oidc.IntrospectionResponse, tokenID, subject, clientID string) error {
	a, err := o.p().AccessByID(tokenID)
	if err != nil || a.Person.UID != subject || a.ClientID != clientID || !o.s.Store.SessionAlive(a.SessionID) {
		return oidc.ErrAccessDenied()
	}
	intro.Active, intro.Subject, intro.ClientID, intro.Scope = true, subject, clientID, oidc.SpaceDelimitedArray(a.Scopes)
	intro.Expiration = oidc.FromTime(a.Expires)
	return nil
}

func (o *oidcStorage) GetPrivateClaimsFromScopes(context.Context, string, string, []string) (map[string]any, error) {
	return nil, nil
}

func (o *oidcStorage) GetKeyByIDAndClientID(context.Context, string, string) (*jose.JSONWebKey, error) {
	return nil, errors.New("no JWT profile")
}

func (o *oidcStorage) ValidateJWTProfileScopes(context.Context, string, []string) ([]string, error) {
	return nil, errors.New("no JWT profile")
}

func (o *oidcStorage) Health(context.Context) error { return nil }
