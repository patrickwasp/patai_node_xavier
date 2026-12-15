package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
