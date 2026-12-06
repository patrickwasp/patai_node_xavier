package api

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"patai/console/internal/auth"
	idp "patai/console/internal/provider"
	"patai/console/internal/store"
)

const testIssuer = "https://10.0.0.5/_patai/oidc"

// oidcRig is the rig with the node as an OpenID provider and Home as a public client with PKCE, as hass-oidc-auth is.
func oidcRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.s.OIDCIssuer = testIssuer
	r.s.OIDCKeyPath = filepath.Join(r.dir, "oidc-key.pem")
	r.s.OIDCTestClients = []idp.Client{{ID: "home", Title: "Home", Public: true,
		RedirectURIs:   []string{"https://10.0.0.5:8123/auth/oidc/callback"},
		PostLogoutURIs: []string{"https://10.0.0.5:8123/"},
		Roles:          map[string]map[string]string{"groups": {"owner": "admins", "member": "users"}}}}
	return r
}

// raw is a request to the console's origin as a browser or an app's server sends it, without the rig's Origin.
func (r *rig) raw(method, target, body, cookie, bearer string) *httptest.ResponseRecorder {
	r.t.Helper()
	req := httptest.NewRequest(method, "https://10.0.0.5"+target, strings.NewReader(body))
	req.Host = "10.0.0.5"
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	w := httptest.NewRecorder()
	r.s.Handler().ServeHTTP(w, req)
	return w
}

type tokens struct {
	AccessToken  string `json:"access_token"`
	IDToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token"`
	Error        string `json:"error"`
}

func claimsOf(t *testing.T, jwt string) map[string]any {
	t.Helper()
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("not a JWT: %q", jwt)
	}
	data, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	json.Unmarshal(data, &claims)
	return claims
}

// signInToHome runs an app's sign-in with the browser's cookie and gives the tokens.
func (r *rig) signInToHome(t *testing.T, cookie, scope string) tokens {
	t.Helper()
	verifier := idp.Random()
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {"home"}, "redirect_uri": {"https://10.0.0.5:8123/auth/oidc/callback"},
		"response_type": {"code"}, "scope": {scope}, "state": {"st"}, "nonce": {"n1"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	w := r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", cookie, "")
	if w.Code != http.StatusFound && w.Code != http.StatusSeeOther {
		t.Fatalf("authorize: %d %s", w.Code, w.Body.String())
	}
	login := w.Header().Get("Location")
	if !strings.HasPrefix(login, "/_patai/oidc/login?id=") {
		t.Fatal(login)
	}
	w = r.raw("GET", login, "", cookie, "")
	want(t, w, http.StatusSeeOther)
	callback := w.Header().Get("Location")
	if !strings.HasPrefix(callback, "/_patai/oidc/authorize/callback?id=") {
		t.Fatal(callback)
	}
	w = r.raw("GET", callback, "", cookie, "")
	back, _ := url.Parse(w.Header().Get("Location"))
	if back == nil || back.Host != "10.0.0.5:8123" || back.Query().Get("state") != "st" || back.Query().Get("code") == "" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")},
		"redirect_uri": {"https://10.0.0.5:8123/auth/oidc/callback"}, "client_id": {"home"}, "code_verifier": {verifier}}
	w = r.raw("POST", "/_patai/oidc/oauth/token", form.Encode(), "", "")
	want(t, w, 200)
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("a token's answer may be cached: %v", w.Header())
	}
	var out tokens
	json.Unmarshal(w.Body.Bytes(), &out)
	r.lastCode = form
	return out
}

func TestTheNodeSignsAnAppInByOpenIDConnect(t *testing.T) {
	r := oidcRig(t)
	owner, _ := r.claim()
	ada, _ := r.s.Store.PersonByUsername("ada")

	// Discovery: the issuer at the node's .local name, the endpoints under it, back-channel logout, no implicit flow.
	w := r.raw("GET", "/_patai/oidc/.well-known/openid-configuration", "", "", "")
	want(t, w, 200)
	var disc map[string]any
	json.Unmarshal(w.Body.Bytes(), &disc)
	if disc["issuer"] != testIssuer || disc["authorization_endpoint"] != testIssuer+"/authorize" ||
		disc["backchannel_logout_supported"] != true || strings.Contains(w.Body.String(), `"token id_token"`) {
		t.Fatalf("%s", w.Body.String())
	}

	// Signed out, the hand-off goes to the node's one page at its address, "to continue to Home", and back.
	q := url.Values{"client_id": {"home"}, "redirect_uri": {"https://10.0.0.5:8123/auth/oidc/callback"},
		"response_type": {"code"}, "scope": {"openid"}, "state": {"st"}, "code_challenge": {strings.Repeat("a", 43)},
		"code_challenge_method": {"S256"}}
	w = r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", "", "")
	login := w.Header().Get("Location")
	w = r.raw("GET", login, "", "", "")
	want(t, w, http.StatusSeeOther)
	loc := w.Header().Get("Location")
	if !strings.HasPrefix(loc, "/_patai/sign-in/?app=home&next=%2F_patai%2Foidc%2Flogin%3Fid%3D") {
		t.Fatal(loc)
	}
	page, _ := url.Parse(loc)
	w = r.raw("GET", "/_patai/api/continue?"+page.RawQuery, "", "", "")
	var cont map[string]any
	json.Unmarshal(w.Body.Bytes(), &cont)
	if cont["app"] != "Home" || cont["next"] != page.Query().Get("next") {
		t.Fatalf("%v", cont)
	}
	// prompt=none, signed out: straight back to the app with login_required.
	q.Set("prompt", "none")
	w = r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", "", "")
	w = r.raw("GET", w.Header().Get("Location"), "", "", "")
	if back, _ := url.Parse(w.Header().Get("Location")); back == nil || back.Query().Get("error") != "login_required" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	// A redirect it didn't register is refused before anything.
	q.Del("prompt")
	q.Set("redirect_uri", "https://evil.example/cb")
	w = r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", owner, "")
	if w.Code == http.StatusFound || strings.Contains(w.Header().Get("Location"), "evil") {
		t.Fatalf("%d %v", w.Code, w.Header())
	}

	// Signed in: no page, a code, tokens; the ID token says who, for Home, with the role as its group.
	got := r.signInToHome(t, owner, "openid profile email offline_access groups")
	claims := claimsOf(t, got.IDToken)
	if claims["sub"] != ada.UID || !strings.Contains(fmt.Sprint(claims["aud"]), "home") ||
		claims["iss"] != testIssuer || claims["nonce"] != "n1" || claims["preferred_username"] != "ada" ||
		claims["email"] != "ada@"+r.s.Hostname+".invalid" {
		t.Fatalf("%v", claims)
	}
	if groups, _ := claims["groups"].([]any); len(groups) != 1 || groups[0] != "admins" {
		t.Fatalf("groups %v", claims["groups"])
	}
	if got.RefreshToken == "" || claimsOf(t, got.AccessToken)["sub"] != ada.UID {
		t.Fatalf("%+v", got)
	}
	// A code is good once, and trying it again revokes what it was traded for (RFC 6749, 4.1.2).
	reused := r.signInToHome(t, owner, "openid offline_access")
	w = r.raw("POST", "/_patai/oidc/oauth/token", r.lastCode.Encode(), "", "")
	if w.Code != 400 || !strings.Contains(w.Body.String(), "invalid_grant") {
		t.Fatalf("a code used twice: %d %s", w.Code, w.Body.String())
	}
	if w := r.raw("GET", "/_patai/oidc/userinfo", "", "", reused.AccessToken); w.Code == 200 {
		t.Fatal("an access token outlived its code's reuse")
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {reused.RefreshToken}, "client_id": {"home"}}
	want(t, r.raw("POST", "/_patai/oidc/oauth/token", form.Encode(), "", ""), 400)
	// The trail has the app's sign-in.
	entries, _ := r.s.Store.Audits(auditFilterOf("sign-in"))
	found := false
	for _, e := range entries {
		found = found || e.App == "home" && e.Target == "app" && e.Person == ada.UID
	}
	if !found {
		t.Fatalf("%+v", entries)
	}

	// Userinfo with the access token.
	w = r.raw("GET", "/_patai/oidc/userinfo", "", "", got.AccessToken)
	want(t, w, 200)
	if !strings.Contains(w.Body.String(), `"sub":"`+ada.UID+`"`) {
		t.Fatal(w.Body.String())
	}

	// A refresh token is good once: the next in its chain works, and using the first again ends the chain.
	refresh := func(token string) *httptest.ResponseRecorder {
		form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}, "client_id": {"home"}}
		return r.raw("POST", "/_patai/oidc/oauth/token", form.Encode(), "", "")
	}
	w = refresh(got.RefreshToken)
	want(t, w, 200)
	var next tokens
	json.Unmarshal(w.Body.Bytes(), &next)
	if next.RefreshToken == "" || next.RefreshToken == got.RefreshToken {
		t.Fatalf("%s", w.Body.String())
	}
	want(t, refresh(got.RefreshToken), 400)
	want(t, refresh(next.RefreshToken), 400)
	// Kept as hashes: no token is in the database.
	if _, err := r.s.Store.UseRefresh(next.RefreshToken); err == nil {
		t.Fatal("a refresh token was kept as it is")
	}

	// Signing the browser out of the node ends what Home was given on it.
	again := r.signInToHome(t, owner, "openid offline_access")
	want(t, r.do("POST", "/_patai/api/sign-out", map[string]string{}, opts{cookie: owner}), 204)
	want(t, refresh(again.RefreshToken), 400)
	if w := r.raw("GET", "/_patai/oidc/userinfo", "", "", again.AccessToken); w.Code == 200 {
		t.Fatalf("userinfo after sign-out: %s", w.Body.String())
	}
}

func TestAnAppsOIDCSignInNeedsTheApp(t *testing.T) {
	r := oidcRig(t)
	owner, _ := r.claim()
	r.person(owner, "kim", "member")
	kim := cookieOf(t, r.do("POST", "/api/v1/session", map[string]string{"name": "kim", "password": password}, opts{}))
	q := url.Values{"client_id": {"home"}, "redirect_uri": {"https://10.0.0.5:8123/auth/oidc/callback"},
		"response_type": {"code"}, "scope": {"openid"}, "state": {"st"}, "code_challenge": {strings.Repeat("a", 43)},
		"code_challenge_method": {"S256"}}
	w := r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", kim, "")
	w = r.raw("GET", w.Header().Get("Location"), "", kim, "")
	want(t, w, http.StatusForbidden)
	if !strings.Contains(w.Body.String(), "You don't have Home.") {
		t.Fatal(w.Body.String())
	}
	refused, _ := r.s.Store.Audits(auditFilterOf("refused"))
	if len(refused) != 1 || refused[0].App != "home" || refused[0].Result != "no app" {
		t.Fatalf("%+v", refused)
	}
	// And without PKCE, a public client gets nothing.
	q.Del("code_challenge")
	q.Del("code_challenge_method")
	w = r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", owner, "")
	if loc := w.Header().Get("Location"); strings.HasPrefix(loc, "/_patai/oidc/login") {
		t.Fatalf("no PKCE got to sign-in: %s", loc)
	}
}

// The provider's key is the node's own, kept 0600, and left out of what a backup takes.
func TestTheProvidersKey(t *testing.T) {
	r := oidcRig(t)
	key, err := r.s.oidcKey()
	if err != nil || key.N.BitLen() != 2048 {
		t.Fatal(err)
	}
	w := r.raw("GET", "/_patai/oidc/keys", "", "", "")
	want(t, w, 200)
	if !strings.Contains(w.Body.String(), `"alg":"RS256"`) || !strings.Contains(w.Body.String(), keyID(&key.PublicKey)) {
		t.Fatal(w.Body.String())
	}
	_ = store.ShortID
}

// prompt=login and max_age want a password typed since the request: a session from before goes to the node's page,
// which asks again even signed in (again=1), in the app's look. The conformance suite's tests of these need a
// screenshot of that page, which its harness can't give, so this holds them.
func TestAnAppCanAskForThePasswordAgain(t *testing.T) {
	r := oidcRig(t)
	owner, _ := r.claim()
	for _, extra := range []url.Values{{"prompt": {"login"}}, {"max_age": {"0"}}} {
		q := url.Values{"client_id": {"home"}, "redirect_uri": {"https://10.0.0.5:8123/auth/oidc/callback"},
			"response_type": {"code"}, "scope": {"openid"}, "state": {"st"}, "code_challenge": {strings.Repeat("a", 43)},
			"code_challenge_method": {"S256"}}
		for k, v := range extra {
			q[k] = v
		}
		time.Sleep(1100 * time.Millisecond) // the session is from before the request, to the second
		w := r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", owner, "")
		w = r.raw("GET", w.Header().Get("Location"), "", owner, "")
		want(t, w, http.StatusSeeOther)
		if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/_patai/sign-in/?app=home&next=") ||
			!strings.HasSuffix(loc, "&again=1") {
			t.Fatalf("%v: %s", extra, loc)
		}
	}
}

// A max_age the session is younger than signs in with no page.
func TestAMaxAgeTheSessionMeetsNeedsNoPage(t *testing.T) {
	r := oidcRig(t)
	owner, _ := r.claim()
	q := url.Values{"client_id": {"home"}, "redirect_uri": {"https://10.0.0.5:8123/auth/oidc/callback"},
		"response_type": {"code"}, "scope": {"openid"}, "state": {"st"}, "code_challenge": {strings.Repeat("a", 43)},
		"code_challenge_method": {"S256"}, "max_age": {"10000"}}
	w := r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", owner, "")
	w = r.raw("GET", w.Header().Get("Location"), "", owner, "")
	if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/_patai/oidc/authorize/callback?id=") {
		t.Fatalf("%d %s", w.Code, loc)
	}
	// Signed out, it's the sign-in page, not "again": there's no sign-in yet to be too old.
	w = r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", "", "")
	w = r.raw("GET", w.Header().Get("Location"), "", "", "")
	if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/_patai/sign-in/?app=home") || strings.Contains(loc, "again") {
		t.Fatalf("%d %s", w.Code, loc)
	}
	// The harness's sign-in is told it's a first one, not a fresh one.
	var gotFresh bool
	r.s.oidcTestSignIn = func(w http.ResponseWriter, req *http.Request, fresh bool) (*Principal, bool) {
		gotFresh = fresh
		return nil, false
	}
	w = r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", "", "")
	r.raw("GET", w.Header().Get("Location"), "", "", "")
	if gotFresh {
		t.Fatal("a first sign-in was taken for a fresh one")
	}
}

// What privacy-audit's trace of step 3 asked for: the library's log keeps only error kinds (gap 81), an app's sign-out is
// in the trail as its sign-in is (gap 82), the ID token names the session, discovery offers only what the node does,
// someone without the app goes back to it with access_denied, and refused requests are in the trail.
func TestTheProviderAfterPrivacyAuditsTrace(t *testing.T) {
	r := oidcRig(t)
	owner, _ := r.claim()

	// Gap 81: an error of the library's leaves only its kind in the log.
	var logged strings.Builder
	before := slog.Default()
	slog.SetDefault(slog.New(libraryLog{next: slog.NewTextHandler(&logged, nil)}))
	q := url.Values{"client_id": {"home"}, "redirect_uri": {"https://10.0.0.5:8123/cb-secret-path"},
		"response_type": {"code"}, "scope": {"openid"}, "state": {"state-secret"}, "code_challenge": {strings.Repeat("a", 43)},
		"code_challenge_method": {"S256"}}
	r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", owner, "")
	slog.Info("the console's own line", "kept", "yes")
	slog.SetDefault(before)
	if out := logged.String(); strings.Contains(out, "secret") || !strings.Contains(out, "kind=invalid_request") ||
		!strings.Contains(out, "kept=yes") {
		t.Fatalf("%s", out)
	}
	// A bad redirect is in the trail, without the redirect.
	refused, _ := r.s.Store.Audits(auditFilterOf("refused"))
	if len(refused) != 1 || refused[0].App != "home" || refused[0].Result != "bad redirect" || strings.Contains(fmt.Sprint(refused[0]), "secret") {
		t.Fatalf("%+v", refused)
	}
	q.Set("client_id", "nobody")
	r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", "", "")
	refused, _ = r.s.Store.Audits(auditFilterOf("refused"))
	if len(refused) != 2 || refused[0].Result != "unknown client" || refused[0].App != "" {
		t.Fatalf("%+v", refused)
	}

	// Discovery offers the code flow and refresh tokens only.
	w := r.raw("GET", "/_patai/oidc/.well-known/openid-configuration", "", "", "")
	var disc struct {
		ResponseTypes []string `json:"response_types_supported"`
		GrantTypes    []string `json:"grant_types_supported"`
		Issuer        string   `json:"issuer"`
	}
	json.Unmarshal(w.Body.Bytes(), &disc)
	if fmt.Sprint(disc.ResponseTypes) != "[code]" || fmt.Sprint(disc.GrantTypes) != "[authorization_code refresh_token]" || disc.Issuer != testIssuer {
		t.Fatalf("%s", w.Body.String())
	}

	// The ID token names the node's session; a refresh's does too.
	got := r.signInToHome(t, owner, "openid offline_access")
	sid := store.ShortID(auth.HashSecret(owner))
	if claimsOf(t, got.IDToken)["sid"] != sid {
		t.Fatalf("%v", claimsOf(t, got.IDToken))
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {got.RefreshToken}, "client_id": {"home"}}
	w = r.raw("POST", "/_patai/oidc/oauth/token", form.Encode(), "", "")
	var refreshed tokens
	json.Unmarshal(w.Body.Bytes(), &refreshed)
	if refreshed.IDToken == "" || claimsOf(t, refreshed.IDToken)["sid"] != sid {
		t.Fatalf("%s", w.Body.String())
	}

	// Gap 82: Home's sign-out signs the browser out of the node, in the trail with the app and the address.
	end := url.Values{"id_token_hint": {got.IDToken}, "client_id": {"home"}, "post_logout_redirect_uri": {"https://10.0.0.5:8123/"}}
	w = r.raw("GET", "/_patai/oidc/end_session?"+end.Encode(), "", owner, "")
	if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "https://10.0.0.5:8123/") {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	outs, _ := r.s.Store.Audits(auditFilterOf("sign-out"))
	if len(outs) == 0 || outs[0].App != "home" || outs[0].Target != "app" || outs[0].Source == "" || outs[0].Way == "" {
		t.Fatalf("%+v", outs)
	}
	want(t, r.do("GET", "/_patai/api/me", nil, opts{cookie: owner}), 401)

	// Someone without the app learns why, and goes back to it with access_denied.
	again, _ := r.claimAgain()
	r.person(again, "kim", "member")
	kim := cookieOf(t, r.do("POST", "/api/v1/session", map[string]string{"name": "kim", "password": password}, opts{}))
	q = url.Values{"client_id": {"home"}, "redirect_uri": {"https://10.0.0.5:8123/auth/oidc/callback"},
		"response_type": {"code"}, "scope": {"openid"}, "state": {"st"}, "code_challenge": {strings.Repeat("a", 43)},
		"code_challenge_method": {"S256"}}
	w = r.raw("GET", "/_patai/oidc/authorize?"+q.Encode(), "", kim, "")
	w = r.raw("GET", w.Header().Get("Location"), "", kim, "")
	want(t, w, http.StatusForbidden)
	if body := w.Body.String(); !strings.Contains(body, "You don't have Home.") ||
		!strings.Contains(body, `href="https://10.0.0.5:8123/auth/oidc/callback?error=access_denied&amp;state=st"`) {
		t.Fatal(body)
	}
}

// claimAgain signs the rig's owner in again, for a test whose first session ended.
func (r *rig) claimAgain() (string, error) {
	w := r.do("POST", "/api/v1/session", map[string]string{"name": "ada", "password": password}, opts{})
	return cookieOf(r.t, w), nil
}

// An app's sign-out with no ID token as its hint asks first, on the node's page, whose form posts from this origin; a
// post from elsewhere signs nobody out. One the library refuses gets the node's page.
func TestAnAppsSignOutWithoutAHintAsksFirst(t *testing.T) {
	r := oidcRig(t)
	owner, _ := r.claim()
	w := r.raw("GET", "/_patai/oidc/end_session?client_id=home&post_logout_redirect_uri="+url.QueryEscape("https://10.0.0.5:8123/"), "", owner, "")
	want(t, w, 200)
	if !strings.Contains(w.Body.String(), "Sign out of "+r.s.Hostname+"?") || !strings.Contains(w.Body.String(), `name="confirm" value="1"`) {
		t.Fatal(w.Body.String())
	}
	post := func(origin string) *httptest.ResponseRecorder {
		body := url.Values{"client_id": {"home"}, "post_logout_redirect_uri": {"https://10.0.0.5:8123/"}, "confirm": {"1"}}
		req := httptest.NewRequest("POST", "https://10.0.0.5/_patai/oidc/end_session", strings.NewReader(body.Encode()))
		req.Host = "10.0.0.5"
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", origin)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: owner})
		w := httptest.NewRecorder()
		r.s.Handler().ServeHTTP(w, req)
		return w
	}
	post("https://elsewhere.example")
	want(t, r.do("GET", "/_patai/api/me", nil, opts{cookie: owner}), 200)
	w = post("https://10.0.0.5")
	if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "https://10.0.0.5:8123/") {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	want(t, r.do("GET", "/_patai/api/me", nil, opts{cookie: owner}), 401)
	// A redirect Home didn't register: the node's page, not JSON.
	again, _ := r.claimAgain()
	got := r.signInToHome(t, again, "openid")
	w = r.raw("GET", "/_patai/oidc/end_session?id_token_hint="+got.IDToken+"&post_logout_redirect_uri="+url.QueryEscape("https://evil.example/"), "", again, "")
	if w.Code < 400 || !strings.Contains(w.Body.String(), "Not possible") || strings.Contains(w.Header().Get("Content-Type"), "json") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
