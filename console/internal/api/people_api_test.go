package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// signInPhone signs in as a phone does: no Origin, no cookie, and a token back.
func (r *rig) signInPhone(name, pw string) string {
	r.t.Helper()
	w := r.do("POST", "/_patai/api/sign-in", map[string]string{"username": name, "password": pw},
		opts{noOrigin: true, headers: map[string]string{"User-Agent": "patai-ios/1.0 (iPhone; iOS 26.1)"}})
	want(r.t, w, 200)
	var out struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &out)
	if out.Token == "" {
		r.t.Fatal("no token for a phone")
	}
	return out.Token
}

func codeOf(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "patai" || u.Host != "connect" {
		t.Fatalf("%q", link)
	}
	return u.Query().Get("code")
}

func TestAMemberChoosesTheirPasswordFirst(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	w := r.do("POST", "/api/v1/people", map[string]any{"username": "Sam", "name": "Sam", "role": "member",
		"apps": []string{}, "current_password": password}, opts{cookie: owner})
	want(t, w, 201)
	var made struct {
		Person   store.Person
		Password string
	}
	json.Unmarshal(w.Body.Bytes(), &made)
	if made.Person.Username != "sam" || !made.Person.MustChange || len(made.Password) != 14 {
		t.Fatalf("%+v", made)
	}
	w = r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "SAM", "password": made.Password}, opts{})
	want(t, w, 200)
	sam := cookieOf(t, w)
	want(t, r.do("GET", "/_patai/api/me", nil, opts{cookie: sam}), 200)
	want(t, r.do("GET", "/_patai/api/devices", nil, opts{cookie: sam}), 403)
	want(t, r.do("POST", "/_patai/api/password", map[string]string{"current": made.Password, "password": "short"}, opts{cookie: sam}), 400)
	want(t, r.do("POST", "/_patai/api/password", map[string]string{"current": made.Password, "password": password}, opts{cookie: sam}), 204)
	want(t, r.do("GET", "/_patai/api/devices", nil, opts{cookie: sam}), 200)
}

func TestAnOwnersSessionReadsAndActsWithoutThePasswordAgain(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	// A phone connected by a code signed the owner in without a password.
	w := r.do("POST", "/_patai/api/connect", nil, opts{cookie: owner})
	want(t, w, 201)
	var code struct{ URL string }
	json.Unmarshal(w.Body.Bytes(), &code)
	w = r.do("POST", "/_patai/api/pair", map[string]string{"code": codeOf(t, code.URL), "device_name": "iPhone"}, opts{noOrigin: true})
	want(t, w, 200)
	var paired struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &paired)
	phone := paired.Token
	// Every console page reads.
	for _, path := range []string{"/api/v1/status", "/api/v1/people", "/api/v1/updates", "/api/v1/backups", "/api/v1/audit", "/api/v1/tokens"} {
		want(t, r.do("GET", path, nil, opts{bearer: phone, noOrigin: true}), 200)
	}
	// An everyday change needs nothing more.
	sam := r.person(owner, "sam", "member", "ai-api")
	want(t, r.do("PATCH", "/api/v1/people/"+sam, map[string]any{"apps": []string{}}, opts{bearer: phone, noOrigin: true}), 200)
	// One that can't be undone still asks for the password, typed for it: the session's sign-in doesn't count.
	gone := map[string]string{"username": "sam", "current_password": ""}
	want(t, r.do("DELETE", "/api/v1/people/"+sam, gone, opts{bearer: phone, noOrigin: true}), 403)
	gone["current_password"] = password
	want(t, r.do("DELETE", "/api/v1/people/"+sam, gone, opts{bearer: phone, noOrigin: true}), 204)
}

func TestConnectPhone(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	r.person(owner, "sam", "member", "ai-api")
	w := r.do("POST", "/api/v1/session", map[string]string{"name": "sam", "password": password}, opts{})
	sam := cookieOf(t, w)
	w = r.do("POST", "/_patai/api/connect", nil, opts{cookie: sam})
	want(t, w, 201)
	var code struct{ URL string }
	json.Unmarshal(w.Body.Bytes(), &code)
	u, _ := url.Parse(code.URL)
	q := u.Query()
	if q.Get("v") != "1" || q.Get("user") != "sam" || q.Get("pin") == "" || q["url"][0] != "https://10.0.0.5" {
		t.Fatalf("%q", code.URL)
	}
	pair := func(c string) *httptest.ResponseRecorder {
		return r.do("POST", "/_patai/api/pair", map[string]string{"code": c, "device_name": "iPhone"},
			opts{noOrigin: true, headers: map[string]string{"User-Agent": "patai-ios/1.0 (iPhone; iOS 26.1)"}})
	}
	w = pair(q.Get("code"))
	want(t, w, 200)
	var paired struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &paired)
	want(t, pair(q.Get("code")), 400)
	// The phone's token reaches the person's own API anywhere.
	w = r.do("GET", "/_patai/api/devices", nil, opts{bearer: paired.Token, noOrigin: true})
	want(t, w, 200)
	var devices struct {
		Devices []store.Session
		This    int64
	}
	json.Unmarshal(w.Body.Bytes(), &devices)
	if len(devices.Devices) != 3 || devices.Devices[0].Device != "patai on iPhone" || devices.Devices[0].Kind != "phone" {
		t.Fatalf("%+v", devices)
	}
	want(t, r.do("DELETE", "/_patai/api/devices/"+itoa(devices.This), nil, opts{cookie: sam}), 204)
	want(t, r.do("GET", "/_patai/api/me", nil, opts{bearer: paired.Token, noOrigin: true}), 401)
}

func TestTriesAtACodeAreThrottled(t *testing.T) {
	r := newRig(t)
	r.claim()
	for range 10 {
		want(t, r.do("POST", "/_patai/api/pair", map[string]string{"code": "nope"}, opts{noOrigin: true}), 400)
	}
	w := r.do("POST", "/_patai/api/pair", map[string]string{"code": "nope"}, opts{noOrigin: true})
	want(t, w, 429)
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
}

func TestASetUpCodeSignsAPhoneInToChooseAPassword(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	uid := r.person(owner, "sam", "member")
	w := r.do("POST", "/api/v1/session", map[string]string{"name": "sam", "password": password}, opts{})
	before := cookieOf(t, w)
	w = r.do("POST", "/api/v1/people/"+uid+"/setup-code", map[string]string{"current_password": password}, opts{cookie: owner})
	want(t, w, 200)
	var out struct{ Setup struct{ URL string } }
	json.Unmarshal(w.Body.Bytes(), &out)
	// It signed them out everywhere first, and their old password is gone.
	want(t, r.do("GET", "/_patai/api/me", nil, opts{cookie: before}), 401)
	want(t, r.do("POST", "/api/v1/session", map[string]string{"name": "sam", "password": password}, opts{}), 401)
	w = r.do("POST", "/_patai/api/pair", map[string]string{"code": codeOf(t, out.Setup.URL)}, opts{noOrigin: true})
	want(t, w, 200)
	var paired struct {
		Token              string
		MustChangePassword bool `json:"must_change_password"`
		Setup              bool
	}
	json.Unmarshal(w.Body.Bytes(), &paired)
	if !paired.MustChangePassword || !paired.Setup || u2(out.Setup.URL).Get("setup") != "1" {
		t.Fatal("a set-up code says so, in its link and its answer, and has them choose a password")
	}
	want(t, r.do("POST", "/_patai/api/password", map[string]string{"password": "their own password"}, opts{bearer: paired.Token, noOrigin: true}), 204)
	want(t, r.do("POST", "/api/v1/session", map[string]string{"name": "sam", "password": "their own password"}, opts{}), 200)
	// Only once: the next change asks for the current password.
	want(t, r.do("POST", "/_patai/api/password", map[string]string{"password": "another one again"}, opts{bearer: paired.Token, noOrigin: true}), 403)
}

func TestOnAnAppsOriginACookieOnlySaysWhoAndSignsOut(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	phone := r.signInPhone("ada", password)
	chat := workloads.AppManifest{Name: "chat", Title: "Chat"}
	app := r.s.personal(false, &chat)
	call := func(method, path, cookie, bearer string) int {
		req := httptest.NewRequest(method, "https://10.0.0.5:8443"+path, strings.NewReader("{}"))
		req.Host = "10.0.0.5:8443"
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
			req.Header.Set("Origin", "https://10.0.0.5:8443")
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		return w.Code
	}
	if code := call("GET", "/_patai/api/me", owner, ""); code != 200 {
		t.Fatalf("me: %d", code)
	}
	for _, path := range []string{"/_patai/api/devices"} {
		if code := call("GET", path, owner, ""); code != 403 {
			t.Fatalf("%s with a cookie: %d", path, code)
		}
		if code := call("GET", path, "", phone); code != 200 {
			t.Fatalf("%s with a phone's token: %d", path, code)
		}
	}
	if code := call("POST", "/_patai/api/connect", owner, ""); code != 403 {
		t.Fatalf("connect with a cookie on an app's origin: %d", code)
	}
}

func TestOwnersSeeDevicesAndAgentsReadTheTrail(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	uid := r.person(owner, "sam", "member")
	r.signInPhone("sam", password)
	r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "sam", "password": "wrong password"}, opts{})
	r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "hunter2-typed-by-mistake", "password": "x"}, opts{})
	audit := r.token(owner, "watcher", "audit")
	viewer := r.token(owner, "screen", "viewer")

	w := r.do("GET", "/api/v1/audit?kind=account&result="+url.QueryEscape("wrong password"), nil, opts{bearer: audit, noOrigin: true})
	want(t, w, 200)
	var refused []store.Audit
	json.Unmarshal(w.Body.Bytes(), &refused)
	if len(refused) != 1 || refused[0].Person != uid || refused[0].PersonName != "sam" || refused[0].Source != "192.0.2.1" {
		t.Fatalf("%+v", refused)
	}
	w = r.do("GET", "/api/v1/audit?result="+url.QueryEscape("unknown name"), nil, opts{bearer: audit, noOrigin: true})
	if strings.Contains(w.Body.String(), "hunter2") || !strings.Contains(w.Body.String(), `"unknown name"`) {
		t.Fatalf("a name that isn't anyone's is kept: %s", w.Body.String())
	}
	want(t, r.do("GET", "/api/v1/audit", nil, opts{bearer: viewer, noOrigin: true}), 403)
	w = r.do("GET", "/api/v1/people/"+uid+"/devices", nil, opts{bearer: audit, noOrigin: true})
	want(t, w, 200)
	var devices []store.Session
	json.Unmarshal(w.Body.Bytes(), &devices)
	if len(devices) != 2 {
		t.Fatalf("%+v", devices)
	}
	// An audit token reads; signing out is an owner's.
	want(t, r.do("DELETE", "/api/v1/people/"+uid+"/devices/"+itoa(devices[0].ID), nil, opts{bearer: audit, noOrigin: true}), 403)
	want(t, r.do("POST", "/api/v1/reboot", nil, opts{bearer: audit, noOrigin: true, idem: "x"}), 403)
	want(t, r.do("DELETE", "/api/v1/people/"+uid+"/devices/"+itoa(devices[0].ID), nil, opts{cookie: owner}), 204)
	want(t, r.do("DELETE", "/api/v1/people/"+uid+"/devices", nil, opts{cookie: owner}), 204)
	w = r.do("GET", "/api/v1/people/"+uid+"/devices", nil, opts{cookie: owner})
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("%s", w.Body.String())
	}
	signouts, _ := r.s.Store.Audits(store.AuditFilter{Action: "sign-out", Person: uid})
	if len(signouts) != 3 || signouts[0].Target != "everywhere, by an owner" || !strings.HasPrefix(signouts[1].Target, "by an owner: patai on iPhone") {
		t.Fatalf("%+v", signouts)
	}
}

func TestEndingASessionClosesWhatsHeldOnIt(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	uid := r.person(owner, "sam", "member", "ai-api")
	phone := r.signInPhone("sam", password)
	p := r.s.sessionPrincipal(phone)
	ctx, release := r.s.signins.hold(context.Background(), p.Session, "ai-api")
	defer release()
	other, release2 := r.s.signins.hold(context.Background(), p.Session, "chat")
	defer release2()
	want(t, r.do("PATCH", "/api/v1/people/"+uid, map[string]any{"apps": []string{}}, opts{cookie: owner}), 200)
	<-ctx.Done()
	if other.Err() != nil {
		t.Fatal("losing one app closed another's")
	}
	want(t, r.do("DELETE", "/api/v1/people/"+uid, map[string]string{"username": "sam", "current_password": password}, opts{cookie: owner}), 204)
	<-other.Done()
	want(t, r.do("GET", "/_patai/api/me", nil, opts{bearer: phone, noOrigin: true}), 401)
}

func TestHealthSaysTheNodeAndItsRestore(t *testing.T) {
	r := newRig(t)
	r.s.NodeID = "4b1e8c1a-1d1b-4a1b-9c1d-1e1f1a1b1c1d"
	r.s.Store.SetMeta("restore_id", "r1")
	w := r.do("GET", "/_patai/api/health", nil, opts{noOrigin: true})
	want(t, w, 200)
	var h map[string]string
	json.Unmarshal(w.Body.Bytes(), &h)
	if h["id"] != r.s.NodeID || h["restore"] != "r1" || h["status"] != "ok" {
		t.Fatalf("%+v", h)
	}
}

// The trail never holds a password, a code, a token or a name typed that isn't anyone's.
func TestTheTrailHoldsNoSecret(t *testing.T) {
	r := newRig(t)
	owner, codes := r.claim()
	secrets := append([]string{password, testCode, "mistyped-secret-name"}, codes...)
	uid := r.person(owner, "sam", "member", "ai-api")
	phone := r.signInPhone("sam", password)
	secrets = append(secrets, phone)
	r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "mistyped-secret-name", "password": "x"}, opts{})
	w := r.do("POST", "/api/v1/people/"+uid+"/password", map[string]string{"current_password": password}, opts{cookie: owner})
	var reset struct{ Password string }
	json.Unmarshal(w.Body.Bytes(), &reset)
	secrets = append(secrets, reset.Password)
	w = r.do("POST", "/api/v1/people/"+uid+"/setup-code", map[string]string{"current_password": password}, opts{cookie: owner})
	var setup struct{ Setup struct{ URL string } }
	json.Unmarshal(w.Body.Bytes(), &setup)
	code := codeOf(t, setup.Setup.URL)
	secrets = append(secrets, code)
	w = r.do("POST", "/_patai/api/pair", map[string]string{"code": code}, opts{noOrigin: true})
	var paired struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &paired)
	secrets = append(secrets, paired.Token)
	audit := r.token(owner, "watcher", "audit")
	secrets = append(secrets, audit)
	r.do("GET", "/api/v1/audit", nil, opts{bearer: audit, noOrigin: true})
	list, _ := r.s.Store.Audits(store.AuditFilter{Limit: 1000})
	if len(list) < 10 {
		t.Fatalf("only %d entries", len(list))
	}
	data, _ := json.Marshal(list)
	for _, secret := range secrets {
		if secret != "" && strings.Contains(string(data), secret) {
			t.Fatalf("the trail holds %q", secret)
		}
	}
	// An audit token runs out unless an owner says otherwise, and never takes days below 0, which would be never.
	want(t, r.do("POST", "/api/v1/tokens", map[string]any{"name": "forever", "scope": "audit", "expires_days": -1,
		"current_password": password}, opts{cookie: owner}), 400)
	tokens, _ := r.s.Store.Tokens()
	for _, tk := range tokens {
		if tk.Scope == "audit" && tk.ExpiresAt == nil {
			t.Fatal("an audit token with no expiry")
		}
	}
	// Each person sees what the trail holds about them.
	want(t, r.do("POST", "/_patai/api/password", map[string]string{"password": "sams own password"}, opts{bearer: paired.Token, noOrigin: true}), 204)
	w = r.do("GET", "/_patai/api/activity", nil, opts{bearer: paired.Token, noOrigin: true})
	want(t, w, 200)
	var mine []store.Audit
	json.Unmarshal(w.Body.Bytes(), &mine)
	for _, a := range mine {
		if a.Person != uid {
			t.Fatalf("someone else's entry: %+v", a)
		}
	}
	if len(mine) < 3 {
		t.Fatalf("%+v", mine)
	}
}

func u2(link string) url.Values {
	u, _ := url.Parse(link)
	return u.Query()
}

// An owner added with a password gets their recovery codes with their first sign-in in a browser, which also says they
// must choose a password: the sign-in page shows the codes first (ui/lib/sign-in-steps.ts), since the node counts them
// as given and never sends them again.
func TestAnOwnerAddedWithAPasswordGetsCodesOnceWithChooseAPassword(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	w := r.do("POST", "/api/v1/people", map[string]any{"username": "ben", "name": "Ben", "role": "owner", "apps": []string{},
		"current_password": password}, opts{cookie: owner})
	want(t, w, 201)
	var made struct{ Password string }
	json.Unmarshal(w.Body.Bytes(), &made)
	type signedIn struct {
		MustChange bool     `json:"must_change_password"`
		Codes      []string `json:"recovery_codes"`
		Left       int      `json:"recovery_codes_left"`
	}
	var first, second signedIn
	w = r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": made.Password}, opts{})
	want(t, w, 200)
	json.Unmarshal(w.Body.Bytes(), &first)
	if !first.MustChange || len(first.Codes) != recoveryCodes || first.Left != recoveryCodes {
		t.Fatalf("first sign-in: %+v", first)
	}
	w = r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": made.Password}, opts{})
	want(t, w, 200)
	json.Unmarshal(w.Body.Bytes(), &second)
	if !second.MustChange || second.Codes != nil || second.Left != recoveryCodes {
		t.Fatalf("second sign-in: %+v", second)
	}
}

// A phone signing an owner in for the first time gets no recovery codes, which its app wouldn't show: the owner's first
// sign-in in a browser does. A phone signs its person out everywhere else, keeping itself.
func TestPhonesGetNoRecoveryCodesAndSignOutOthers(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	w := r.do("POST", "/api/v1/people", map[string]any{"username": "bo", "name": "Bo", "role": "owner", "apps": []string{},
		"current_password": password}, opts{cookie: owner})
	var made struct{ Password string }
	json.Unmarshal(w.Body.Bytes(), &made)
	w = r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "bo", "password": made.Password}, opts{noOrigin: true})
	want(t, w, 200)
	if strings.Contains(w.Body.String(), "recovery_codes\"") {
		t.Fatal(w.Body.String())
	}
	var phone struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &phone)
	want(t, r.do("POST", "/_patai/api/password", map[string]string{"current": made.Password, "password": password},
		opts{bearer: phone.Token, noOrigin: true}), 204)
	w = r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "bo", "password": password}, opts{})
	if !strings.Contains(w.Body.String(), `"recovery_codes":[`) {
		t.Fatal(w.Body.String())
	}
	browser := cookieOf(t, w)
	want(t, r.do("DELETE", "/_patai/api/devices?others=true", nil, opts{bearer: phone.Token, noOrigin: true}), 204)
	want(t, r.do("GET", "/_patai/api/me", nil, opts{bearer: phone.Token, noOrigin: true}), 200)
	want(t, r.do("GET", "/_patai/api/me", nil, opts{cookie: browser}), 401)
}
