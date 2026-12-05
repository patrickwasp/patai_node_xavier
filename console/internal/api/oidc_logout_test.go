package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"

	"patai/console/internal/auth"
	"patai/console/internal/store"
)

// appBackchannel is an app's back-channel logout endpoint, which keeps the logout tokens it's sent.
type appBackchannel struct {
	srv    *httptest.Server
	tokens chan string
}

func newBackchannel(t *testing.T) *appBackchannel {
	b := &appBackchannel{tokens: make(chan string, 16)}
	b.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		r.ParseForm()
		b.tokens <- r.PostForm.Get("logout_token")
	}))
	t.Cleanup(b.srv.Close)
	return b
}

// next is the next logout token the app got, checked against the node's keys, as its header and claims.
func (b *appBackchannel) next(t *testing.T, r *rig) (map[string]any, map[string]any) {
	t.Helper()
	var token string
	select {
	case token = <-b.tokens:
	case <-time.After(5 * time.Second):
		t.Fatal("no logout token came")
	}
	key, _ := r.s.oidcKey()
	signed, err := jose.ParseSigned(token, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := signed.Verify(&key.PublicKey)
	if err != nil {
		t.Fatal("the logout token's signature doesn't check")
	}
	var claims map[string]any
	json.Unmarshal(payload, &claims)
	head, _ := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[0])
	var header map[string]any
	json.Unmarshal(head, &header)
	return header, claims
}

func (b *appBackchannel) none(t *testing.T) {
	t.Helper()
	select {
	case <-b.tokens:
		t.Fatal("a logout token came that shouldn't have")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestSigningOutReachesAnAppByBackChannel(t *testing.T) {
	r := oidcRig(t)
	bc := newBackchannel(t)
	r.s.OIDCTestClients[0].Backchannel = bc.srv.URL + "/bc"
	owner, _ := r.claim()
	ada, _ := r.s.Store.PersonByUsername("ada")

	// One browser signed in to Home signs out: Home gets a logout token for that session.
	r.signInToHome(t, owner, "openid")
	want(t, r.do("POST", "/_patai/api/sign-out", map[string]string{}, opts{cookie: owner}), 204)
	header, claims := bc.next(t, r)
	if header["typ"] != "logout+jwt" || header["alg"] != "RS256" {
		t.Fatalf("%v", header)
	}
	events, _ := claims["events"].(map[string]any)
	if _, ok := events[backchannelEvent]; !ok || claims["iss"] != testIssuer || claims["aud"] != "home" ||
		claims["sid"] != store.ShortID(auth.HashSecret(owner)) || claims["sub"] != ada.UID || claims["nonce"] != nil ||
		claims["jti"] == "" {
		t.Fatalf("%v", claims)
	}
	// A session that never signed in to Home ends with no token for it.
	other := cookieOf(t, r.do("POST", "/api/v1/session", map[string]string{"name": "ada", "password": password}, opts{}))
	want(t, r.do("POST", "/_patai/api/sign-out", map[string]string{}, opts{cookie: other}), 204)
	bc.none(t)

	// Signed out everywhere: one for the person, by sub alone, whichever sessions signed in.
	again := cookieOf(t, r.do("POST", "/api/v1/session", map[string]string{"name": "ada", "password": password}, opts{}))
	r.signInToHome(t, again, "openid")
	want(t, r.do("DELETE", "/_patai/api/devices", nil, opts{cookie: again}), 204)
	seen := map[string]bool{}
	for range 2 {
		_, claims := bc.next(t, r)
		if claims["sid"] != nil {
			seen["session"] = claims["sid"] == store.ShortID(auth.HashSecret(again))
		} else {
			seen["person"] = claims["sub"] == ada.UID
		}
	}
	if !seen["session"] || !seen["person"] {
		t.Fatalf("%v", seen)
	}
	// The trail says Home was told, each time.
	told := 0
	for range 50 {
		entries, _ := r.s.Store.Audits(auditFilterOf("sign-out"))
		told = 0
		for _, e := range entries {
			if e.App == "home" && e.Target == "app" && e.Result == "ok" {
				told++
			}
		}
		if told == 3 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if told != 3 {
		t.Fatalf("%d entries", told)
	}
}

// fakeAdapter is an app without back-channel logout, told through its own API.
type fakeAdapter struct {
	mu    sync.Mutex
	calls []string
}

func (f *fakeAdapter) EndPerson(_ context.Context, uid string, gone bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, uid+map[bool]string{true: " gone", false: " out"}[gone])
	return nil
}

func (f *fakeAdapter) waitFor(t *testing.T, n int) []string {
	t.Helper()
	for range 50 {
		f.mu.Lock()
		got := append([]string(nil), f.calls...)
		f.mu.Unlock()
		if len(got) >= n {
			return got
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the adapter heard %d times, not %d", len(f.calls), n)
	return nil
}

func TestAnAppWithoutBackChannelHearsThroughItsAdapter(t *testing.T) {
	r := oidcRig(t)
	adapter := &fakeAdapter{}
	r.s.OIDCAdapters = map[string]OIDCAdapter{"home": adapter}
	owner, _ := r.claim()
	ada, _ := r.s.Store.PersonByUsername("ada")
	// Choosing her first password signs kim out everywhere else, which Home hears of.
	kim := r.person(owner, "kim", "member")
	if got := adapter.waitFor(t, 1); got[0] != kim+" out" {
		t.Fatalf("%v", got)
	}
	adapter.calls = nil

	// One browser's sign-out doesn't reach it: it can only end all of a person's sessions (decision 6).
	r.signInToHome(t, owner, "openid")
	want(t, r.do("POST", "/_patai/api/sign-out", map[string]string{}, opts{cookie: owner}), 204)
	time.Sleep(200 * time.Millisecond)
	if len(adapter.calls) != 0 {
		t.Fatalf("%v", adapter.calls)
	}
	// Signed out everywhere: the person's off and on again; removed: gone.
	again := cookieOf(t, r.do("POST", "/api/v1/session", map[string]string{"name": "ada", "password": password}, opts{}))
	want(t, r.do("DELETE", "/_patai/api/devices", nil, opts{cookie: again}), 204)
	if got := adapter.waitFor(t, 1); got[0] != ada.UID+" out" {
		t.Fatalf("%v", got)
	}
	third := cookieOf(t, r.do("POST", "/api/v1/session", map[string]string{"name": "ada", "password": password}, opts{}))
	want(t, r.do("DELETE", "/api/v1/people/"+kim, map[string]any{"username": "kim", "current_password": password},
		opts{cookie: third}), 204)
	if got := adapter.waitFor(t, 2); got[1] != kim+" gone" {
		t.Fatalf("%v", got)
	}
}

func TestARestoreSignsEveryoneOutOfApps(t *testing.T) {
	r := oidcRig(t)
	bc := newBackchannel(t)
	r.s.OIDCTestClients[0].Backchannel = bc.srv.URL + "/bc"
	r.claim()
	ada, _ := r.s.Store.PersonByUsername("ada")
	r.s.oidcAfterRestore()
	bc.none(t) // never restored

	r.s.Store.SetMeta("restore_id", "r1")
	r.s.oidcAfterRestore()
	_, claims := bc.next(t, r)
	if claims["sub"] != ada.UID || claims["sid"] != nil {
		t.Fatalf("%v", claims)
	}
	for range 50 {
		if seen, _ := r.s.Store.Meta("oidc_restore_seen"); seen == "r1" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if seen, _ := r.s.Store.Meta("oidc_restore_seen"); seen != "r1" {
		t.Fatal("the restore wasn't marked as seen")
	}
	r.s.oidcAfterRestore()
	bc.none(t) // once
}
