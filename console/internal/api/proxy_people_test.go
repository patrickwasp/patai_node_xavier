package api

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"patai/console/internal/certs"
	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// peopleApp is the rig's Chat, signing its people in to the node, with its pages answering what they were sent.
func (r *rig) peopleApp(t *testing.T) (http.Handler, string, chan *http.Request) {
	t.Helper()
	seen := make(chan *http.Request, 8)
	pages := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		seen <- req
		io.WriteString(w, "chat")
	})
	key := r.chatApp(t, nil, nil, pages, false)
	path := filepath.Join(r.s.AppsPath, "chat", "manifest.json")
	data, _ := os.ReadFile(path)
	var m map[string]any
	json.Unmarshal(data, &m)
	m["people"] = map[string]any{"sign_in": "node", "open": []string{"/api/v1/health"}}
	m["ui"] = map[string]any{"port": 8443, "service": "pages", "cookies": []string{"chat_theme"}}
	data, _ = json.Marshal(m)
	os.WriteFile(path, data, 0o644)
	r.s.PeopleKey = &certs.KeyFile{Path: filepath.Join(r.dir, "people-key.pem")}
	app, err := workloads.ReadApp(r.s.AppsPath, "chat")
	if err != nil {
		t.Fatal(err)
	}
	return r.s.AppUI(*app), key, seen
}

type appReq struct {
	method, path, cookie, bearer, origin, accept string
	extra                                        map[string]string
}

func callApp(h http.Handler, a appReq) *httptest.ResponseRecorder {
	if a.method == "" {
		a.method = "GET"
	}
	req := httptest.NewRequest(a.method, "https://10.0.0.5:8443"+a.path, strings.NewReader("{}"))
	req.Host = "10.0.0.5:8443"
	cookies := "chat_theme=dark; immich_access_token=photos-own"
	if a.cookie != "" {
		cookies += "; " + sessionCookie + "=" + a.cookie
	}
	req.Header.Set("Cookie", cookies)
	if a.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+a.bearer)
	}
	if a.origin != "" {
		req.Header.Set("Origin", a.origin)
	}
	if a.accept != "" {
		req.Header.Set("Accept", a.accept)
	}
	for k, v := range a.extra {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// verify checks an assertion against the node's /keys, as an app does, and gives its claims.
func verify(t *testing.T, r *rig, appKey, token string) map[string]any {
	t.Helper()
	req := httptest.NewRequest("GET", "http://172.17.0.1:18000/keys", nil)
	req.Header.Set("Authorization", "Bearer "+appKey)
	w := httptest.NewRecorder()
	r.s.AppsHandler().ServeHTTP(w, req)
	want(t, w, 200)
	var set struct{ Keys []map[string]string }
	json.Unmarshal(w.Body.Bytes(), &set)
	parts := strings.Split(token, ".")
	if len(set.Keys) != 1 || len(parts) != 3 {
		t.Fatalf("%s %q", w.Body.String(), token)
	}
	dec := func(s string) []byte {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(dec(set.Keys[0]["x"])),
		Y: new(big.Int).SetBytes(dec(set.Keys[0]["y"]))}
	sig := dec(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(pub, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("the assertion's signature doesn't check")
	}
	var header map[string]string
	json.Unmarshal(dec(parts[0]), &header)
	if header["alg"] != "ES256" || header["kid"] != set.Keys[0]["kid"] {
		t.Fatalf("%v", header)
	}
	var claims map[string]any
	json.Unmarshal(dec(parts[1]), &claims)
	return claims
}

func TestTheProxySignsPeopleInToAnApp(t *testing.T) {
	r := newRig(t)
	h, appKey, seen := r.peopleApp(t)
	owner, _ := r.claim()

	// Signed out: a page goes to the sign-in page and back, anything else is a 401.
	w := callApp(h, appReq{path: "/c/1?x=2", accept: "text/html"})
	want(t, w, 303)
	if loc := w.Header().Get("Location"); loc != "/_patai/sign-in?next=%2Fc%2F1%3Fx%3D2" {
		t.Fatal(loc)
	}
	want(t, callApp(h, appReq{path: "/api/v1/chats"}), 401)
	// Its health check is open, and a browser can't send an assertion of its own.
	want(t, callApp(h, appReq{path: "/api/v1/health", extra: map[string]string{assertionHeader: "forged"}}), 200)
	if req := <-seen; req.Header.Get(assertionHeader) != "" {
		t.Fatal("a browser's assertion reached the app")
	}
	// The sign-in page is the node's, on the app's own origin.
	r.s.UI = mapFS("sign-in/index.html", "<html>sign in")
	w = callApp(h, appReq{path: "/_patai/sign-in?next=%2F"})
	want(t, w, 200)
	if !strings.Contains(w.Body.String(), "sign in") {
		t.Fatal(w.Body.String())
	}

	// Signed in: the app gets the person's assertion, its own cookies, and nothing of the node's.
	want(t, callApp(h, appReq{path: "/api/v1/chats", cookie: owner}), 200)
	req := <-seen
	if _, err := req.Cookie(sessionCookie); err == nil {
		t.Fatal("the node's cookie reached the app")
	}
	if c, err := req.Cookie("chat_theme"); err != nil || c.Value != "dark" {
		t.Fatal("the app's own cookie didn't reach it")
	}
	if _, err := req.Cookie("immich_access_token"); err == nil {
		t.Fatal("another app's cookie reached it")
	}
	claims := verify(t, r, appKey, req.Header.Get(assertionHeader))
	ada, _ := r.s.Store.PersonByUsername("ada")
	if claims["sub"] != ada.UID || claims["aud"] != "chat" || claims["role"] != "owner" || claims["preferred_username"] != "ada" ||
		claims["iss"] != "patai:"+r.s.NodeID || claims["sid"] == "" || claims["kind"] != "browser" {
		t.Fatalf("%v", claims)
	}
	if exp := int64(claims["exp"].(float64)); exp-time.Now().Unix() > 61 || exp < time.Now().Unix() {
		t.Fatalf("exp %d", exp)
	}
	// Devices says the session used the app from its first request, before its use is written to disk.
	w = r.do("GET", "/_patai/api/devices", nil, opts{cookie: owner})
	want(t, w, 200)
	var devices struct{ Devices []store.Session }
	json.Unmarshal(w.Body.Bytes(), &devices)
	if len(devices.Devices) != 1 || !slices.Contains(devices.Devices[0].Apps, "chat") {
		t.Fatalf("%+v", devices.Devices)
	}

	// A change with the cookie from another origin is refused, from its own taken.
	want(t, callApp(h, appReq{method: "POST", path: "/api/v1/chats", cookie: owner, origin: "https://10.0.0.5:9443"}), 403)
	want(t, callApp(h, appReq{method: "POST", path: "/api/v1/chats", cookie: owner, origin: "https://10.0.0.5:8443"}), 200)
	<-seen
	// A WebSocket is a GET any page can open with the cookie: held to the same rule.
	ws := map[string]string{"Connection": "Upgrade", "Upgrade": "websocket"}
	want(t, callApp(h, appReq{path: "/api/v1/computer/terminal", cookie: owner, origin: "https://10.0.0.5:9443", extra: ws}), 403)
}

func TestAPersonWithoutTheAppGetsNothingOfIt(t *testing.T) {
	r := newRig(t)
	h, appKey, seen := r.peopleApp(t)
	owner, _ := r.claim()
	r.person(owner, "sam", "member")
	r.person(owner, "kim", "member", "chat")
	sam := cookieOf(t, r.do("POST", "/api/v1/session", map[string]string{"name": "sam", "password": password}, opts{}))
	w := callApp(h, appReq{path: "/", cookie: sam, accept: "text/html"})
	want(t, w, 403)
	if !strings.Contains(w.Body.String(), "You don't have Chat.") {
		t.Fatal(w.Body.String())
	}
	want(t, callApp(h, appReq{path: "/api/v1/chats", cookie: sam}), 403)
	if len(seen) != 0 {
		t.Fatal("the app saw a request from someone without it")
	}
	// A phone's token reaches it, and goes no further than the proxy.
	phone := r.signInPhone("kim", password)
	want(t, callApp(h, appReq{path: "/api/v1/chats", bearer: phone}), 200)
	req := <-seen
	if req.Header.Get("Authorization") != "" {
		t.Fatal("the phone's token reached the app")
	}
	if claims := verify(t, r, appKey, req.Header.Get(assertionHeader)); claims["preferred_username"] != "kim" || claims["role"] != "member" ||
		claims["kind"] != "phone" {
		t.Fatalf("%v", claims)
	}
	refused, _ := r.s.Store.Audits(auditFilterOf("refused"))
	if len(refused) != 1 || refused[0].App != "chat" || refused[0].Result != "no app" || refused[0].Target != "GET /" {
		t.Fatalf("%+v", refused)
	}
	// Only a path's first part goes in the trail: the rest can be a share link's key.
	r.person(owner, "lee", "member")
	lee := cookieOf(t, r.do("POST", "/api/v1/session", map[string]string{"name": "lee", "password": password}, opts{}))
	want(t, callApp(h, appReq{path: "/share/key-0123456789-secret/photo.jpg", cookie: lee}), 403)
	refused, _ = r.s.Store.Audits(auditFilterOf("refused"))
	if data, _ := json.Marshal(refused); strings.Contains(string(data), "key-0123456789-secret") || refused[0].Target != "GET /share" {
		t.Fatalf("%s", data)
	}
}

func TestAnAppHearsOfItsPeople(t *testing.T) {
	r := newRig(t)
	_, appKey, _ := r.peopleApp(t)
	owner, _ := r.claim()
	srv := httptest.NewServer(r.s.AppsHandler())
	defer srv.Close()
	get := func(path string) (*http.Response, string) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+appKey)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if path == "/people/events" {
			return resp, ""
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(body)
	}
	events, _ := get("/people/events")
	defer events.Body.Close()
	reader := bufio.NewReader(events.Body)
	next := func() string {
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(line, "event: ") {
				return strings.TrimSpace(strings.TrimPrefix(line, "event: "))
			}
		}
	}
	time.Sleep(50 * time.Millisecond)
	kim := r.person(owner, "kim", "member", "chat")
	if e := next(); e != "added" {
		t.Fatal(e)
	}
	_, body := get("/people")
	if !strings.Contains(body, `"username":"kim"`) || !strings.Contains(body, `"username":"ada"`) {
		t.Fatal(body)
	}
	want(t, r.do("PATCH", "/api/v1/people/"+kim, map[string]any{"apps": []string{}}, opts{cookie: owner}), 200)
	if e := next(); e != "lost_app" {
		t.Fatal(e)
	}
	_, body = get("/people")
	if strings.Contains(body, "kim") {
		t.Fatal(body)
	}
	if resp, body := get("/people/" + kim); resp.StatusCode != 200 || !strings.Contains(body, `"has_app":false`) {
		t.Fatal(body)
	}
	want(t, r.do("DELETE", "/api/v1/people/"+kim, map[string]string{"username": "kim", "current_password": password}, opts{cookie: owner}), 204)
	if e := next(); e != "removed" {
		t.Fatal(e)
	}
	if resp, _ := get("/people/" + kim); resp.StatusCode != 404 {
		t.Fatalf("%d", resp.StatusCode)
	}
}

func TestATokenTheNodeDoesntKnowIsInTheTrail(t *testing.T) {
	r := newRig(t)
	h, _, _ := r.peopleApp(t)
	owner, _ := r.claim()
	const token = "patai_notatokenthisnodemade0123456789abcdefghij"
	phone := map[string]string{"User-Agent": "patai-ios/1.0 (iPhone; iOS 26.1)"}
	// A phone left with an old token keeps trying: one entry an hour from its address, counted.
	for range 3 {
		want(t, callApp(h, appReq{path: "/api/v1/chats/" + token, bearer: token, extra: phone}), 401)
	}
	want(t, r.do("GET", "/_patai/api/me", nil, opts{bearer: token, noOrigin: true, headers: phone}), 401)
	want(t, r.do("GET", "/v1/models", nil, opts{bearer: token, noOrigin: true, headers: phone}), 401)
	// A browser's stale cookie goes to the sign-in, and isn't written; nor is a request that sent nothing.
	want(t, callApp(h, appReq{path: "/api/v1/chats", cookie: "stale"}), 401)
	want(t, callApp(h, appReq{path: "/api/v1/chats"}), 401)
	// A token the node knows isn't refused.
	want(t, callApp(h, appReq{path: "/api/v1/chats", cookie: owner}), 200)

	list, err := r.s.Store.Audits(store.AuditFilter{Kind: store.KindAccount, Result: store.UnknownToken})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("%+v", list)
	}
	byApp := map[string]store.Audit{}
	for _, a := range list {
		byApp[a.App] = a
		if a.Person != "" || a.Actor != "" || a.Session != "" || a.Action != "refused" || a.Device != "patai on iPhone" ||
			a.Way != "lan" || a.Source == "" {
			t.Fatalf("%+v", a)
		}
		if strings.Contains(fmt.Sprintf("%+v", a), token[7:15]) {
			t.Fatalf("the token is in the trail: %+v", a)
		}
	}
	if byApp["chat"].Count != 3 || byApp["chat"].Target != "GET /api" || byApp["console"].Count != 1 ||
		byApp["api"].Target != "GET /v1" {
		t.Fatalf("%+v", byApp)
	}
}

// An app with a sign-in page of its own (patai_docs notes/app-sign-in.md, 1): a signed-out page goes there, the page and
// what it loads are open, and signing in on the app's origin keeps an owner's recovery codes for the console's.
func TestAnAppsOwnSignInPage(t *testing.T) {
	r := newRig(t)
	_, _, seen := r.peopleApp(t)
	path := filepath.Join(r.s.AppsPath, "chat", "manifest.json")
	data, _ := os.ReadFile(path)
	var m map[string]any
	json.Unmarshal(data, &m)
	m["people"] = map[string]any{"sign_in": "node", "page": "/sign-in", "open": []string{"/api/v1/health", "/_next/static/"}}
	data, _ = json.Marshal(m)
	os.WriteFile(path, data, 0o644)
	app, err := workloads.ReadApp(r.s.AppsPath, "chat")
	if err != nil {
		t.Fatal(err)
	}
	h := r.s.AppUI(*app)
	owner, _ := r.claim()

	w := callApp(h, appReq{path: "/c/1?x=2", accept: "text/html"})
	want(t, w, 303)
	if loc := w.Header().Get("Location"); loc != "/sign-in?next=%2Fc%2F1%3Fx%3D2" {
		t.Fatal(loc)
	}
	want(t, callApp(h, appReq{path: "/api/v1/chats"}), 401)
	for _, open := range []string{"/sign-in?next=%2F", "/_next/static/chunks/app.js"} {
		want(t, callApp(h, appReq{path: open, accept: "text/html"}), 200)
		if req := <-seen; req.Header.Get(assertionHeader) != "" {
			t.Fatal("an open page got an assertion")
		}
	}
	// Not a prefix: the page is one path.
	want(t, callApp(h, appReq{path: "/sign-in/other", accept: "text/html"}), 303)

	// An owner added on People who first signs in on the app's page: no codes in the answer, which says they wait.
	w = r.do("POST", "/api/v1/people", map[string]any{"username": "bo", "name": "Bo", "role": "owner", "apps": []string{"chat"},
		"current_password": password}, opts{cookie: owner})
	want(t, w, 201)
	var made struct{ Password string }
	json.Unmarshal(w.Body.Bytes(), &made)
	signIn := func(pw string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"username": "bo", "password": pw})
		req := httptest.NewRequest("POST", "https://10.0.0.5:8443/_patai/api/sign-in", strings.NewReader(string(body)))
		req.Host = "10.0.0.5:8443"
		req.Header.Set("Origin", "https://10.0.0.5:8443")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	w = signIn(made.Password)
	want(t, w, 200)
	bo := cookieOf(t, w)
	var answer map[string]any
	json.Unmarshal(w.Body.Bytes(), &answer)
	if answer["must_change_password"] != true || answer["recovery_codes"] != nil || answer["recovery_codes_waiting"] != true {
		t.Fatalf("%v", answer)
	}
	// Made with a password: their pages go to the app's page, to choose one there.
	w = callApp(h, appReq{path: "/", cookie: bo, accept: "text/html"})
	want(t, w, 303)
	if loc := w.Header().Get("Location"); loc != "/sign-in?next=%2F" {
		t.Fatal(loc)
	}
	req := httptest.NewRequest("POST", "https://10.0.0.5:8443/_patai/api/password",
		strings.NewReader(`{"current":"`+made.Password+`","password":"`+password+`"}`))
	req.Host = "10.0.0.5:8443"
	req.Header.Set("Origin", "https://10.0.0.5:8443")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: bo})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	want(t, w, 204)
	want(t, callApp(h, appReq{path: "/api/v1/chats", cookie: bo}), 200)
	<-seen

	// The codes are on the console's origin only, for the owner's browser, once.
	var me map[string]any
	w = r.do("GET", "/_patai/api/me", nil, opts{cookie: bo})
	want(t, w, 200)
	json.Unmarshal(w.Body.Bytes(), &me)
	if me["recovery_codes_waiting"] != true {
		t.Fatalf("%v", me)
	}
	codes := httptest.NewRequest("POST", "https://10.0.0.5:8443/_patai/api/recovery-codes", strings.NewReader("{}"))
	codes.Host = "10.0.0.5:8443"
	codes.Header.Set("Origin", "https://10.0.0.5:8443")
	codes.AddCookie(&http.Cookie{Name: sessionCookie, Value: bo})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, codes)
	want(t, w, 403)
	w = r.do("POST", "/_patai/api/recovery-codes", nil, opts{cookie: bo})
	want(t, w, 200)
	var shown struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	json.Unmarshal(w.Body.Bytes(), &shown)
	if len(shown.RecoveryCodes) != recoveryCodes {
		t.Fatalf("%s", w.Body.String())
	}
	want(t, r.do("POST", "/_patai/api/recovery-codes", nil, opts{cookie: bo}), 409)
	w = r.do("GET", "/_patai/api/me", nil, opts{cookie: bo})
	json.Unmarshal(w.Body.Bytes(), &me)
	if me["recovery_codes_waiting"] != false {
		t.Fatalf("%v", me)
	}
	// A member is never given any.
	r.person(owner, "kim", "member", "chat")
	kim := cookieOf(t, r.do("POST", "/api/v1/session", map[string]string{"name": "kim", "password": password}, opts{}))
	want(t, r.do("POST", "/_patai/api/recovery-codes", nil, opts{cookie: kim}), 403)
}

// The node's sign-in page in an app's look (patai_docs notes/app-sign-in.md, 1): its origin says the app's title, line,
// colours and mark; the console's says none.
func TestTheSignInPageWearsTheAppsLook(t *testing.T) {
	r := newRig(t)
	r.peopleApp(t)
	dir := filepath.Join(r.s.AppsPath, "chat")
	data, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	var m map[string]any
	json.Unmarshal(data, &m)
	m["look"] = map[string]any{"line": "Yours, on this node.", "mark": "mark.svg",
		"accent":     map[string]string{"light": "#1c1c1c", "dark": "#f0f0f0"},
		"background": map[string]string{"light": "#f7f7f7", "dark": "#0f0f0f"}}
	data, _ = json.Marshal(m)
	os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644)
	os.WriteFile(filepath.Join(dir, "mark.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o644)
	app, err := workloads.ReadApp(r.s.AppsPath, "chat")
	if err != nil {
		t.Fatal(err)
	}
	h := r.s.AppUI(*app)

	w := callApp(h, appReq{path: "/_patai/api/look"})
	want(t, w, 200)
	var got struct {
		Look struct {
			Title, Line, Mark  string
			Accent, Background map[string]string
		}
	}
	json.Unmarshal(w.Body.Bytes(), &got)
	if got.Look.Title != app.Title || got.Look.Line != "Yours, on this node." || got.Look.Mark != "/_patai/look/mark.svg" ||
		got.Look.Accent["dark"] != "#f0f0f0" || got.Look.Background["light"] != "#f7f7f7" {
		t.Fatalf("%s", w.Body.String())
	}
	w = callApp(h, appReq{path: "/_patai/look/mark.svg"})
	want(t, w, 200)
	if w.Header().Get("Content-Type") != "image/svg+xml" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") ||
		!strings.HasPrefix(w.Body.String(), "<svg") {
		t.Fatalf("%v %s", w.Header(), w.Body.String())
	}
	// The console's origin is the node's own look.
	w = r.do("GET", "/_patai/api/look", nil, opts{})
	want(t, w, 200)
	if strings.TrimSpace(w.Body.String()) != `{"look":null}` {
		t.Fatal(w.Body.String())
	}
	want(t, r.do("GET", "/_patai/look/mark.svg", nil, opts{}), 404)
}
