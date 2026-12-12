package api

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"patai/console/internal/store"
)

// builtUI is a build as console/web's would be: a page with its boot script and the mark for its data, an asset in its
// three forms, and routes.json.
func builtUI(routes string) fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte(`<!doctype html><html><head><meta charset="utf-8">` + bootstrapMark +
			`</head><body><script>boot()</script></body></html>`)},
		"_patai/app/immutable/entry/start.js":        {Data: []byte("raw js")},
		"_patai/app/immutable/entry/start.js.br":     {Data: []byte("br js")},
		"_patai/app/immutable/entry/start.js.gz":     {Data: []byte("gz js")},
		"_patai/app/immutable/assets/Geist-x1.woff2": {Data: []byte("font")},
		"_patai/app/version.json":                    {Data: []byte(`{"version":"1"}`)},
		"_patai/app/routes.json":                     {Data: []byte(routes)},
		"icon.svg":                                   {Data: []byte("<svg/>")},
		"icon.svg.gz":                                {Data: []byte("gz svg")},
	}
}

const testRoutes = `{
	"fonts": ["/_patai/app/immutable/assets/Geist-x1.woff2", "/_patai/app/immutable/assets/Gone-x3.woff2", "/elsewhere.woff2"],
	"all": ["/api/v1/session"],
	"owner": ["/api/v1/capabilities"],
	"pages": {"/status/": ["/api/v1/status"], "/people/": ["/api/v1/people"], "/apps/app/": ["/api/v1/jobs/{id}"],
		"/apps/[app]/": ["/api/v1/jobs/{app}"], "/apps/[app]/models/[service]/": ["/api/v1/jobs/{app}-{service}"]},
	"public": {"/_patai/sign-in/": ["/_patai/api/health", "/_patai/api/me", "/_patai/api/continue?app={app?}&next={next?}"], "/claim/": []}
}`

func get(r *rig, path, cookie, encoding string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "https://10.0.0.5"+path, nil)
	req.Host = "10.0.0.5"
	if encoding != "" {
		req.Header.Set("Accept-Encoding", encoding)
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	w := httptest.NewRecorder()
	r.s.Handler().ServeHTTP(w, req)
	return w
}

func TestAssetsAreSentCompressedAsBuilt(t *testing.T) {
	r := newRig(t)
	r.s.UI = builtUI(testRoutes)
	js := "/_patai/app/immutable/entry/start.js"
	for _, c := range []struct{ accept, coding, body string }{
		{"gzip, deflate, br, zstd", "br", "br js"},
		{"gzip", "gzip", "gz js"},
		{"br;q=0, gzip;q=0.8", "gzip", "gz js"},
		{"", "", "raw js"},
		{"identity", "", "raw js"},
	} {
		w := get(r, js, "", c.accept)
		want(t, w, 200)
		h := w.Header()
		if h.Get("Content-Encoding") != c.coding || w.Body.String() != c.body {
			t.Fatalf("%q: got %q %q", c.accept, h.Get("Content-Encoding"), w.Body.String())
		}
		if h.Get("Content-Type") != "text/javascript; charset=utf-8" || h.Get("Vary") != "Accept-Encoding" ||
			h.Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Fatalf("%q: headers %v", c.accept, h)
		}
	}
	// A file at the root that isn't hashed is kept an hour; one with no compressed form goes as it is.
	w := get(r, "/icon.svg", "", "br, gzip")
	if w.Header().Get("Content-Type") != "image/svg+xml" || w.Header().Get("Content-Encoding") != "gzip" ||
		w.Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Fatal(w.Header())
	}
	w = get(r, "/_patai/app/immutable/assets/Geist-x1.woff2", "", "br")
	if w.Header().Get("Content-Type") != "font/woff2" || w.Header().Get("Content-Encoding") != "" || w.Body.String() != "font" {
		t.Fatal(w.Header(), w.Body.String())
	}
	if got := get(r, "/_patai/app/version.json", "", "").Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatal(got)
	}
	// The compressed files aren't files of their own, folders aren't listed, and nothing else is under /_patai/app/.
	want(t, get(r, js+".br", "", ""), 404)
	want(t, get(r, "/_patai/app/immutable/", "", ""), 404)
	want(t, get(r, "/_patai/app/nothing.js", "", ""), 404)
}

// bootOf is the first data in a page.
func bootOf(t *testing.T, w *httptest.ResponseRecorder) bootstrap {
	t.Helper()
	body := w.Body.String()
	_, rest, ok := strings.Cut(body, `<script id="__CONSOLE_BOOTSTRAP__" type="application/json">`)
	if !ok {
		t.Fatalf("no data in %s", body)
	}
	data, _, _ := strings.Cut(rest, "</script>")
	var boot bootstrap
	if err := json.Unmarshal([]byte(data), &boot); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	return boot
}

func TestPagesComeWithTheirFirstData(t *testing.T) {
	r := newRig(t)
	r.s.UI = builtUI(testRoutes)
	owner, _ := r.claim()
	// A name that would end the script early, or open a comment, if it weren't escaped.
	want(t, r.do("PUT", "/_patai/api/me", map[string]string{"name": `</script><!--<script>alert(1)</script>`},
		opts{cookie: owner}), 200)

	w := get(r, "/status/", owner, "")
	want(t, w, 200)
	body := w.Body.String()
	if strings.Count(body, "</script>") != 2 || strings.Contains(body, "<!--<") || !strings.Contains(body, `</script>`) {
		t.Fatalf("the name broke out of the data: %s", body)
	}
	boot := bootOf(t, w)
	if boot.Identity["state"] != "claimed" || boot.Identity["name"] != "patai-0001" {
		t.Fatal(boot.Identity)
	}
	for _, path := range []string{"/api/v1/session", "/api/v1/capabilities", "/api/v1/status"} {
		if _, ok := boot.Data[path]; !ok {
			t.Fatalf("no %s in %v %v", path, boot.Data, boot.Errors)
		}
	}
	var session struct {
		Display string `json:"display_name"`
	}
	json.Unmarshal(boot.Data["/api/v1/session"], &session)
	if !strings.HasPrefix(session.Display, "</script>") {
		t.Fatalf("the session said %q", session.Display)
	}

	h := w.Header()
	sum := sha256.Sum256([]byte("boot()"))
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self' 'sha256-"+
		base64.StdEncoding.EncodeToString(sum[:])+"';") {
		t.Fatal(csp)
	}
	if h.Get("Cache-Control") != "no-store" || h.Get("X-Frame-Options") != "DENY" || h.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatal(h)
	}
	// The fonts routes.json names are asked for with the page, if the build has them; no other.
	if !strings.Contains(body, `<head><link rel="preload" href="/_patai/app/immutable/assets/Geist-x1.woff2" as="font" type="font/woff2" crossorigin><meta`) ||
		strings.Count(body, `rel="preload"`) != 1 {
		t.Fatal(body)
	}
	// Gzipped for a browser that takes it.
	if w := get(r, "/status/", owner, "gzip, br"); w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatal(w.Header())
	}
	// A query parameter goes into a page's GETs; one it hasn't got leaves that GET out.
	boot = bootOf(t, get(r, "/apps/app/?id=1", owner, ""))
	if _, asked := boot.Errors["/api/v1/jobs/1"]; !asked {
		t.Fatalf("%v %v", boot.Data, boot.Errors)
	}
	boot = bootOf(t, get(r, "/apps/app/", owner, ""))
	for path := range boot.Errors {
		if strings.HasPrefix(path, "/api/v1/jobs/") {
			t.Fatal(path)
		}
	}
	// A page with a [name] in its path gives that segment to its GETs, over a query parameter of the same name; a page
	// of the exact path wins over it.
	boot = bootOf(t, get(r, "/apps/chat/?app=other", owner, ""))
	if _, asked := boot.Errors["/api/v1/jobs/chat"]; !asked || len(boot.Errors) != 1 {
		t.Fatalf("%v %v", boot.Data, boot.Errors)
	}
	boot = bootOf(t, get(r, "/apps/chat/models/llama-cpp/", owner, ""))
	if _, asked := boot.Errors["/api/v1/jobs/chat-llama-cpp"]; !asked {
		t.Fatalf("%v %v", boot.Data, boot.Errors)
	}
	for _, path := range []string{"/apps/chat/models/", "/apps/chat/people/x/"} {
		boot = bootOf(t, get(r, path, owner, ""))
		for asked := range boot.Errors {
			if strings.HasPrefix(asked, "/api/v1/jobs/") {
				t.Fatal(path, asked)
			}
		}
	}
}

func TestMatchPage(t *testing.T) {
	for _, c := range []struct {
		pattern, at string
		want        map[string]string
	}{
		{"/apps/[app]/", "/apps/chat/", map[string]string{"app": "chat"}},
		{"/apps/[app]/models/[service]/", "/apps/chat/models/llama-cpp/", map[string]string{"app": "chat", "service": "llama-cpp"}},
		{"/apps/[app]/", "/apps/", nil},
		{"/apps/[app]/", "/apps/chat/people/", nil},
		{"/apps/[app]/people/", "/apps/chat/keys/", nil},
	} {
		got, ok := matchPage(c.pattern, c.at)
		if ok != (c.want != nil) || len(got) != len(c.want) {
			t.Fatal(c, got, ok)
		}
		for k, v := range c.want {
			if got[k] != v {
				t.Fatal(c, got)
			}
		}
	}
}

func TestAMemberGetsOnlyTheirOwn(t *testing.T) {
	r := newRig(t)
	r.s.UI = builtUI(testRoutes)
	owner, _ := r.claim()
	member := r.user(owner, "ana", "member")
	boot := bootOf(t, get(r, "/people/", member, ""))
	if _, ok := boot.Data["/api/v1/capabilities"]; ok {
		t.Fatal("a member got an owner's first GETs")
	}
	if _, ok := boot.Data["/api/v1/people"]; ok || boot.Errors["/api/v1/people"].Status != 403 {
		t.Fatalf("%v", boot.Errors)
	}
}

func TestPagesSendVisitorsWhereTheyCanGo(t *testing.T) {
	r := newRig(t)
	r.s.UI = builtUI(testRoutes)
	// Unclaimed: everything goes to the claim, which shows.
	w := get(r, "/status/", "", "")
	if w.Code != 303 || w.Header().Get("Location") != "/claim/" {
		t.Fatal(w.Code, w.Header())
	}
	want(t, get(r, "/claim/", "", ""), 200)

	owner, _ := r.claim()
	// Signed out: the sign-in page, which comes back here.
	w = get(r, "/status/?x=1", "", "")
	if w.Code != 303 || w.Header().Get("Location") != "/_patai/sign-in/?next="+url.QueryEscape("/status/?x=1") {
		t.Fatal(w.Code, w.Header())
	}
	// The sign-in page shows to anyone, and says who's signed in, or that nobody is.
	boot := bootOf(t, get(r, "/_patai/sign-in/?next=%2Fstatus%2F", "", ""))
	if boot.Errors["/_patai/api/me"].Status != 401 || boot.Data["/_patai/api/health"] == nil {
		t.Fatalf("%v %v", boot.Data, boot.Errors)
	}
	if _, ok := boot.Data["/_patai/api/continue?app=&next=%2Fstatus%2F"]; !ok {
		t.Fatalf("%v", boot.Data)
	}
	boot = bootOf(t, get(r, "/_patai/sign-in/", owner, ""))
	if boot.Data["/_patai/api/me"] == nil {
		t.Fatalf("%v", boot.Errors)
	}
	// A path that's neither a page nor a file is the app's to say isn't there.
	want(t, get(r, "/no/such/page/", owner, ""), 200)
	// Only GET and HEAD.
	want(t, r.do("POST", "/status/", nil, opts{cookie: owner}), 405)
}

func TestARecoveryPageHasNoData(t *testing.T) {
	r := newRig(t)
	r.s.UI = builtUI(testRoutes)
	r.s.Mode, r.s.Fault = ModeRecovery, "state can't be read"
	boot := bootOf(t, get(r, "/status/", "", ""))
	if boot.Identity["state"] != "recovery" || boot.Identity["fault"] != "state can't be read" || len(boot.Data) != 0 {
		t.Fatalf("%v %v", boot.Identity, boot.Data)
	}
	// With no state to read, the open health check still answers.
	r.s.Store = nil
	want(t, get(r, "/_patai/api/health", "", ""), 200)
}

// follow opens /api/events as cookie, and gives each event's topic as it comes.
func follow(t *testing.T, srv *httptest.Server, cookie string) (<-chan string, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" ||
		resp.Header.Get("Cache-Control") != "no-cache, no-transform" || resp.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("%d %v", resp.StatusCode, resp.Header)
	}
	topics := make(chan string, 16)
	go func() {
		defer resp.Body.Close()
		defer close(topics)
		lines := bufio.NewScanner(resp.Body)
		for lines.Scan() {
			if topic, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				topics <- topic
			}
		}
	}()
	return topics, cancel
}

func nextTopic(t *testing.T, topics <-chan string) string {
	t.Helper()
	select {
	case topic := <-topics:
		return topic
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
		return ""
	}
}

func TestEventsTellOpenPagesWhatChanged(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	member := r.user(owner, "ana", "member")
	srv := httptest.NewServer(r.s.Handler())
	defer srv.Close()

	ownerTopics, stopOwner := follow(t, srv, owner)
	memberTopics, stopMember := follow(t, srv, member)
	if nextTopic(t, ownerTopics) != "hello" || nextTopic(t, memberTopics) != "hello" {
		t.Fatal("no hello")
	}
	if !r.s.Watched() {
		t.Fatal("followers aren't watching")
	}
	r.s.RootdChanged("network-status")
	r.s.RootdChanged("apps-shown")
	if a, b := nextTopic(t, ownerTopics), nextTopic(t, ownerTopics); a != "network" || b != "apps" {
		t.Fatal(a, b)
	}
	// A member hears only whether apps are on.
	if topic := nextTopic(t, memberTopics); topic != "apps" {
		t.Fatal(topic)
	}
	// A job queued is told at once.
	w := r.do("POST", "/api/v1/updates/check", nil, opts{cookie: owner, idem: "k1"})
	want(t, w, 202)
	if topic := nextTopic(t, ownerTopics); topic != "job" {
		t.Fatal(topic)
	}

	// A page that goes away leaves nothing behind.
	stopOwner()
	stopMember()
	deadline := time.Now().Add(2 * time.Second)
	for r.s.Events.Following() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := r.s.Events.Following(); n != 0 {
		t.Fatalf("%d still following", n)
	}
	// Signed out, there's nothing to follow.
	req, _ := http.NewRequest("GET", srv.URL+"/api/events", nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatal(resp.StatusCode)
	}
}

func TestFillQuery(t *testing.T) {
	q := url.Values{"name": {"a b&c"}}
	for in, out := range map[string]string{
		"/api/v1/x?name={name}": "/api/v1/x?name=a+b%26c",
		"/api/v1/x?id={id}":     "",
		"/api/v1/x?id={id?}":    "/api/v1/x?id=",
		"/api/v1/plain":         "/api/v1/plain",
	} {
		if got := fillQuery(in, q); got != out {
			t.Fatalf("%s: got %q, want %q", in, got, out)
		}
	}
}

type agedHelper struct {
	fakeRootd
	age time.Duration
}

func (a *agedHelper) Age(string) time.Duration { return a.age }

func TestAKeptClockIsMovedOnToNow(t *testing.T) {
	out := `{"now_ms":1000,"synced":true}`
	if got := clockNow(out, &fakeRootd{}); got != out {
		t.Fatal(got)
	}
	var moved struct {
		Now    int64 `json:"now_ms"`
		Synced bool  `json:"synced"`
	}
	json.Unmarshal([]byte(clockNow(out, &agedHelper{age: 1500 * time.Millisecond})), &moved)
	if moved.Now != 2500 || !moved.Synced {
		t.Fatalf("%+v", moved)
	}
}

// followAs opens /api/events with a cookie or a bearer token, and gives each event's topic as it comes; the channel
// closes when the stream ends.
func followAs(t *testing.T, srv *httptest.Server, cookie, bearer string) (<-chan string, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events", nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := srv.Client().Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("%v %v", err, resp)
	}
	topics := make(chan string, 16)
	go func() {
		defer resp.Body.Close()
		defer close(topics)
		lines := bufio.NewScanner(resp.Body)
		for lines.Scan() {
			if topic, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				topics <- topic
			}
		}
	}()
	if got := nextTopic(t, topics); got != "hello" {
		t.Fatalf("no hello: %s", got)
	}
	return topics, cancel
}

// endsSoon says how a stream ended, well before its next heartbeat: with a "session" event, or just closed.
func endsSoon(t *testing.T, topics <-chan string) (signedOut bool) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case topic, open := <-topics:
			if !open {
				return signedOut
			}
			if topic == "session" {
				signedOut = true
			}
		case <-deadline:
			t.Fatal("the stream is still open")
		}
	}
}

func TestARoleChangeClosesAStreamAtOnce(t *testing.T) {
	r := newRig(t)
	ada, _ := r.claim()
	ben := r.user(ada, "ben", "owner")
	srv := httptest.NewServer(r.s.Handler())
	defer srv.Close()

	topics, stop := followAs(t, srv, ben, "")
	defer stop()
	person, _ := r.s.Store.PersonByUsername("ben")
	want(t, r.do("PATCH", "/api/v1/people/"+person.UID, map[string]any{"role": "member", "current_password": password},
		opts{cookie: ada}), 200)
	// Closed at once, not at the next heartbeat; still signed in, so not told to sign in.
	if endsSoon(t, topics) {
		t.Fatal("a role change said the session ended")
	}
	// Opened again, it has a member's topics: no jobs, no network.
	topics, stop2 := followAs(t, srv, ben, "")
	defer stop2()
	r.s.JobChanged(1)
	r.s.RootdChanged("network-status")
	r.s.RootdChanged("apps-shown")
	if got := nextTopic(t, topics); got != "apps" {
		t.Fatalf("a member heard %s", got)
	}
}

func TestSigningOutElsewhereEndsAStreamAtOnce(t *testing.T) {
	r := newRig(t)
	ada, _ := r.claim()
	srv := httptest.NewServer(r.s.Handler())
	defer srv.Close()

	topics, stop := followAs(t, srv, ada, "")
	defer stop()
	other := r.signIn("ada")
	want(t, r.do("DELETE", "/_patai/api/devices", nil, opts{cookie: other}), 204)
	if !endsSoon(t, topics) {
		t.Fatal("a signed-out stream wasn't told so")
	}
}

func TestRevokingEndsAStreamAtOnce(t *testing.T) {
	r := newRig(t)
	ada, _ := r.claim()
	ana := r.user(ada, "ana", "member")
	srv := httptest.NewServer(r.s.Handler())
	defer srv.Close()

	// An owner signs a person out of every device.
	topics, stop := followAs(t, srv, ana, "")
	defer stop()
	person, _ := r.s.Store.PersonByUsername("ana")
	want(t, r.do("DELETE", "/api/v1/people/"+person.UID+"/devices", nil, opts{cookie: ada}), 204)
	if !endsSoon(t, topics) {
		t.Fatal("a revoked session's stream wasn't told it ended")
	}

	// A token deleted.
	secret := r.token(ada, "watcher", "viewer")
	topics, stop2 := followAs(t, srv, "", secret)
	defer stop2()
	tokens := r.do("GET", "/api/v1/tokens", nil, opts{cookie: ada})
	var list []struct {
		ID   int64
		Name string
	}
	json.Unmarshal(tokens.Body.Bytes(), &list)
	var id int64
	for _, tk := range list {
		if tk.Name == "watcher" {
			id = tk.ID
		}
	}
	want(t, r.do("DELETE", "/api/v1/tokens/"+itoa(id), map[string]string{"current_password": password}, opts{cookie: ada}), 204)
	if !endsSoon(t, topics) {
		t.Fatal("a deleted token's stream wasn't told it ended")
	}
}

func TestEachEventChecksTheCallerFirst(t *testing.T) {
	r := newRig(t)
	ada, _ := r.claim()
	ben := r.user(ada, "ben", "owner")
	srv := httptest.NewServer(r.s.Handler())
	defer srv.Close()

	topics, stop := followAs(t, srv, ben, "")
	defer stop()
	// The role changes behind the stream's back, with nothing to close it: the next event isn't sent.
	person, _ := r.s.Store.PersonByUsername("ben")
	if _, err := r.s.Store.SetRole(person.UID, "member", store.Audit{Action: "person-role", Result: "ok"}); err != nil {
		t.Fatal(err)
	}
	r.s.RootdChanged("network-status")
	select {
	case topic := <-topics:
		if topic == "network" {
			t.Fatal("an owner's event went to a member")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the stream is still open")
	}
	if endsSoon(t, topics) {
		t.Fatal("told to sign in")
	}
}
