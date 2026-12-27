package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"patai/console/internal/store"
)

// An app with people hears that a session ended, by the sid its assertions carried and nothing of whose it was: here
// one browser's sign-out, after which the app sends that browser nothing more, such as Chat's notifications.
func TestAnAppHearsASessionEnded(t *testing.T) {
	r := newRig(t)
	_, appKey, _ := r.peopleApp(t)
	owner, _ := r.claim()
	srv := httptest.NewServer(r.s.AppsHandler())
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/people/events", nil)
	req.Header.Set("Authorization", "Bearer "+appKey)
	events, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Body.Close()
	type got struct {
		kind  string
		event personEvent
	}
	heard := make(chan got, 32)
	go func() {
		reader := bufio.NewReader(events.Body)
		kind := ""
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				close(heard)
				return
			}
			switch {
			case strings.HasPrefix(line, "event: "):
				kind = strings.TrimSpace(strings.TrimPrefix(line, "event: "))
			case strings.HasPrefix(line, "data: "):
				var e personEvent
				json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &e)
				heard <- got{kind, e}
			}
		}
	}()
	time.Sleep(50 * time.Millisecond)

	kim := r.person(owner, "kim", "member", "chat")
	p, err := r.s.Store.PersonByUID(kim)
	if err != nil {
		t.Fatal(err)
	}
	sids := func() map[string]bool {
		sessions, err := r.s.Store.SessionsOf(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, se := range sessions {
			out[store.ShortID(se.Hash)] = true
		}
		return out
	}
	before := sids()
	browser := r.signIn("kim")
	var ours string
	for sid := range sids() {
		if !before[sid] {
			ours = sid
		}
	}
	if ours == "" {
		t.Fatal("no new session")
	}

	want(t, r.do("POST", "/_patai/api/sign-out", map[string]string{}, opts{cookie: browser}), 204)
	deadline := time.After(3 * time.Second)
	for {
		select {
		case g, open := <-heard:
			if !open {
				t.Fatal("the stream closed")
			}
			if g.kind != "signed_out" || g.event.Sid != ours {
				continue
			}
			if g.event.ID != "" || g.event.Username != "" || g.event.App != "chat" {
				t.Fatalf("it says more than the session: %+v", g.event)
			}
			return
		case <-deadline:
			t.Fatal("no signed_out for the session")
		}
	}
}

// An app that missed a signed_out, as across a restore or while its stream was down, asks after each session it
// knows: there while it is and its person has the app, else gone.
func TestAnAppAsksAfterASession(t *testing.T) {
	r := newRig(t)
	_, appKey, _ := r.peopleApp(t)
	owner, _ := r.claim()
	srv := httptest.NewServer(r.s.AppsHandler())
	defer srv.Close()
	status := func(sid string, key string) int {
		req, _ := http.NewRequest("GET", srv.URL+"/sessions/"+sid, nil)
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	sidOf := func(uid string, signIn func() string) (string, string) {
		p, err := r.s.Store.PersonByUID(uid)
		if err != nil {
			t.Fatal(err)
		}
		known := map[string]bool{}
		sessions, _ := r.s.Store.SessionsOf(p.ID)
		for _, se := range sessions {
			known[store.ShortID(se.Hash)] = true
		}
		cookie := signIn()
		sessions, _ = r.s.Store.SessionsOf(p.ID)
		for _, se := range sessions {
			if sid := store.ShortID(se.Hash); !known[sid] {
				return sid, cookie
			}
		}
		t.Fatal("no new session")
		return "", ""
	}

	kim := r.person(owner, "kim", "member", "chat")
	sid, browser := sidOf(kim, func() string { return r.signIn("kim") })
	if got := status(sid, appKey); got != http.StatusNoContent {
		t.Fatalf("a live session: %d", got)
	}
	if got := status(sid, "wrong-key"); got == http.StatusNoContent {
		t.Fatalf("another key: %d", got)
	}
	for _, other := range []string{"000000000000", "not-a-sid", strings.ToUpper(sid)} {
		if got := status(other, appKey); got != http.StatusNotFound {
			t.Fatalf("%s: %d", other, got)
		}
	}
	// Without the app, it's gone for the app.
	want(t, r.do("PATCH", "/api/v1/people/"+kim, map[string]any{"apps": []string{}}, opts{cookie: owner}), 200)
	if got := status(sid, appKey); got != http.StatusNotFound {
		t.Fatalf("its person lost the app: %d", got)
	}
	lee := r.person(owner, "lee", "member")
	leeSid, _ := sidOf(lee, func() string { return r.signIn("lee") })
	if got := status(leeSid, appKey); got != http.StatusNotFound {
		t.Fatalf("someone without the app: %d", got)
	}
	want(t, r.do("PATCH", "/api/v1/people/"+kim, map[string]any{"apps": []string{"chat"}}, opts{cookie: owner}), 200)
	sid, browser = sidOf(kim, func() string { return r.signIn("kim") })
	if got := status(sid, appKey); got != http.StatusNoContent {
		t.Fatalf("given the app again: %d", got)
	}
	want(t, r.do("POST", "/_patai/api/sign-out", map[string]string{}, opts{cookie: browser}), 204)
	if got := status(sid, appKey); got != http.StatusNotFound {
		t.Fatalf("signed out: %d", got)
	}
}

// Someone's apps hear of a sign-in and of what changes of their account, once each, naming the device but never an
// owner's, and of a change that ends their sessions before those end: Chat reaches the devices it's about to drop.
func TestAnAppHearsAnAccountChanged(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	r.peopleApp(t)
	owner, _ := r.claim()
	kim := r.person(owner, "kim", store.RoleMember, "chat")
	r.person(owner, "lee", store.RoleMember)
	events, done := r.s.feed.subscribe("chat")
	defer done()
	// What came of an act: each account event, and "ended" for the sessions that ended with it, in order.
	after := func(act func()) []string {
		act()
		list := []string{}
		for {
			select {
			case e := <-events:
				switch e.Type {
				case "account":
					if e.ID != kim {
						t.Fatalf("someone else's: %+v", e)
					}
					list = append(list, fmt.Sprintf("%s %q %t", e.Change, e.Device, e.ByOwner))
				case "signed_out":
					if len(list) == 0 || list[len(list)-1] != "ended" {
						list = append(list, "ended")
					}
				}
			case <-time.After(200 * time.Millisecond):
				return list
			}
		}
	}
	expect := func(what string, got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Fatalf("%s: %q, not %q", what, got, want)
		}
	}
	var cookie string
	expect("a sign-in", after(func() {
		w := r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "kim", "password": password},
			opts{headers: map[string]string{"User-Agent": "Mozilla/5.0 (X11; Linux x86_64; rv:147.0) Gecko/20100101 Firefox/147.0"}})
		want(t, w, 200)
		cookie = cookieOf(t, w)
	}), `signed_in "Firefox on Linux" false`)
	expect("someone without the app", after(func() { r.signIn("lee") }))
	expect("a wrong password", after(func() {
		want(t, r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "kim", "password": "not hers at all"}, opts{}), 401)
	}))
	var codes []string
	expect("two-step on", after(func() { _, codes = authenticator(t, r, cookie) }))
	expect("a recovery code for a code", after(func() { cookie, _ = signInWith(t, r, "kim", codes[0], true) }),
		`recovery_code "" false`)
	expect("two-step off", after(func() {
		want(t, r.do("DELETE", "/_patai/api/two-step/authenticator", map[string]string{"current_password": password}, opts{cookie: cookie}), 204)
	}), `two_step_off "" false`)
	expect("two-step reset", after(func() {
		authenticator(t, r, cookie)
		want(t, r.do("DELETE", "/api/v1/people/"+kim+"/two-step", map[string]string{"current_password": password}, opts{cookie: owner}), 204)
	}), `two_step_off "" true`, "ended")
	cookie = r.signIn("kim")
	expect("recovering", after(func() {
		_, codes = authenticator(t, r, cookie)
		want(t, r.do("POST", "/_patai/api/recover", map[string]string{"username": "kim", "code": codes[0], "second_code": codes[1],
			"password": "another fine password"}, opts{}), 200)
	}), `signed_in "" false`, `recovery_code "" false`, "ended")
	expect("a reset", after(func() {
		want(t, r.do("POST", "/api/v1/people/"+kim+"/password", map[string]string{"current_password": password}, opts{cookie: owner}), 200)
	}), `password_reset "" true`, "ended")
}
