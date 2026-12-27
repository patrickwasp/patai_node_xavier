package api

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// What an app whose people sign in to the node reads on the gateway for apps, with its own key (patai_docs
// notes/people.md, 2):
//
//   - GET /keys, the public key its people's assertions are signed with;
//   - GET /people, those who have the app, and GET /people/{id}, one, with has_app, or 404 for an id the node doesn't
//     know, which is what tells an app that was off to delete someone's data;
//   - GET /people/events, server-sent events as people are added with it, changed, given it, lose it or are removed,
//     and as a session ends, however it ends (`signed_out`, with the session's `sid` and no person); and `account`, for
//     a sign-in or a change to someone's account that they should hear of (accountChanged);
//   - GET /sessions/{sid}, 204 while that session is there and its person has the app, else 404: so an app that missed
//     a `signed_out`, as across a restore or while its stream was down, stops what it does for the session.
//
// An app deletes someone's data only on removed, or for a 404 when it checks those it knows. Never because a list came
// back short.
func (s *Server) appPeople(app string) *workloads.People {
	for _, m := range workloads.ReadApps(s.AppsPath) {
		if m.Name == app && m.People != nil && m.People.SignIn == workloads.SignInNode {
			return m.People
		}
	}
	return nil
}

type appPerson struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	HasApp   bool   `json:"has_app"`
}

func personForApp(p store.Person, app string) appPerson {
	return appPerson{ID: p.UID, Username: p.Username, Name: p.Name, Role: p.Role, HasApp: p.Has(app)}
}

// peopleGateway answers the paths above, or says it didn't take the request.
func (s *Server) peopleGateway(w http.ResponseWriter, r *http.Request, app string) bool {
	path := r.URL.Path
	if r.Method != http.MethodGet || (path != "/keys" && path != "/people" && !strings.HasPrefix(path, "/people/") &&
		!strings.HasPrefix(path, "/sessions/")) {
		return false
	}
	if s.appPeople(app) == nil {
		apiError(w, http.StatusForbidden, "invalid_request_error", "people_not_declared", "this app's manifest doesn't sign people in to the node")
		return true
	}
	switch {
	case path == "/keys":
		s.keys(w, r)
	case path == "/people":
		people, err := s.Store.People()
		if err != nil {
			s.failStore(w, err)
			return true
		}
		list := []appPerson{}
		for _, p := range people {
			if p.Has(app) {
				list = append(list, personForApp(p, app))
			}
		}
		writeJSON(w, http.StatusOK, list)
	case path == "/people/events":
		s.peopleEvents(w, r, app)
	case strings.HasPrefix(path, "/sessions/"):
		s.appSession(w, strings.TrimPrefix(path, "/sessions/"), app)
	default:
		p, err := s.Store.PersonByUID(strings.TrimPrefix(path, "/people/"))
		if err == store.ErrNotFound {
			apiError(w, http.StatusNotFound, "invalid_request_error", "no_such_person", "the node doesn't know this person")
			return true
		}
		if err != nil {
			s.failStore(w, err)
			return true
		}
		writeJSON(w, http.StatusOK, personForApp(p, app))
	}
	return true
}

func (s *Server) peopleEvents(w http.ResponseWriter, r *http.Request, app string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, http.StatusInternalServerError, "internal", "can't stream")
		return
	}
	events, done := s.feed.subscribe(app)
	defer done()
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 3000\n\n")
	flusher.Flush()
	beat := time.NewTicker(15 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, open := <-events:
			if !open {
				// Too slow to keep up: the app checks everyone when it comes back.
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, jsonLine(e))
			flusher.Flush()
		case <-beat.C:
			fmt.Fprint(w, ": still here\n\n")
			flusher.Flush()
		}
	}
}

// sidPattern is a session's short id as apps know it (store.ShortID): 12 hex digits.
var sidPattern = regexp.MustCompile(`^[0-9a-f]{12}$`)

// appSession says whether a session an app knows is still there for it: 204, or 404 when it ended, its person is gone
// or lost the app, or the node never had it. Nothing else of the session.
func (s *Server) appSession(w http.ResponseWriter, sid, app string) {
	gone := func() {
		apiError(w, http.StatusNotFound, "invalid_request_error", "no_such_session", "the node has no such session")
	}
	if !sidPattern.MatchString(sid) {
		gone()
		return
	}
	se, err := s.Store.SessionBySID(sid)
	if err == store.ErrNotFound {
		gone()
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	p, err := s.Store.PersonByID(se.UserID)
	if err == store.ErrNotFound || (err == nil && !p.Has(app)) {
		gone()
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
