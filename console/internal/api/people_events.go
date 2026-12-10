package api

import (
	"slices"
	"sync"

	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// What apps hear of people (patai_docs notes/people.md, 2): someone added with the app, changed, given it, losing it, or
// removed from the node. Apps with people follow these on the gateway for apps, and check those they know at start, so
// one that was off hears of a removal then.
type personEvent struct {
	Type     string `json:"type"` // added, changed, got_app, lost_app or removed
	ID       string `json:"id"`
	Username string `json:"username,omitempty"`
	Name     string `json:"name,omitempty"`
	Role     string `json:"role,omitempty"`
	App      string `json:"app,omitempty"`
}

type peopleFeed struct {
	mu   sync.Mutex
	subs map[chan personEvent]string // to each app's stream, by app
}

func (f *peopleFeed) subscribe(app string) (chan personEvent, func()) {
	ch := make(chan personEvent, 64)
	f.mu.Lock()
	if f.subs == nil {
		f.subs = map[chan personEvent]string{}
	}
	f.subs[ch] = app
	f.mu.Unlock()
	return ch, func() {
		f.mu.Lock()
		delete(f.subs, ch)
		f.mu.Unlock()
	}
}

// send gives an event to the apps it's for: an empty app is every app's.
func (f *peopleFeed) send(e personEvent, apps ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for ch, app := range f.subs {
		if len(apps) > 0 && !slices.Contains(apps, app) {
			continue
		}
		e := e
		e.App = app
		select {
		case ch <- e:
		default:
			// A stream that can't keep up is closed, and its app checks everyone when it comes back.
			close(ch)
			delete(f.subs, ch)
		}
	}
}

func eventOf(kind string, p store.Person) personEvent {
	return personEvent{Type: kind, ID: p.UID, Username: p.Username, Name: p.Name, Role: p.Role}
}

// appsOf is the apps a person has, an owner every one there is.
func (s *Server) appsOf(p store.Person) []string {
	list := []string{}
	for _, app := range s.appsWithPeople() {
		if p.Has(app.Name) {
			list = append(list, app.Name)
		}
	}
	return list
}

func (s *Server) peopleAdded(p store.Person) {
	if apps := s.appsOf(p); len(apps) > 0 {
		s.feed.send(eventOf("added", p), apps...)
	}
}

// peopleChanged tells apps what changed of someone, and closes what's open on their sessions for an app they lost.
func (s *Server) peopleChanged(before, after store.Person) {
	s.forgetAssertions()
	// Their event streams were opened with their old role's topics: they close at once, and reopen with the new.
	if before.Role != after.Role {
		s.streams.closeFor(personStreams(after.UID))
	}
	was, now := s.appsOf(before), s.appsOf(after)
	var lost []string
	for _, app := range was {
		if !slices.Contains(now, app) {
			lost = append(lost, app)
			s.feed.send(eventOf("lost_app", after), app)
		}
	}
	for _, app := range now {
		if !slices.Contains(was, app) {
			s.feed.send(eventOf("got_app", after), app)
		}
	}
	if before.Name != after.Name || before.Role != after.Role {
		if len(now) > 0 {
			s.feed.send(eventOf("changed", after), now...)
		}
	}
	// An upstream app signs its people in by OpenID Connect: their tokens for one they lost end too.
	for _, app := range workloads.ReadApps(s.AppsPath) {
		if app.People != nil && app.People.SignIn == workloads.SignInOIDC && personHasApp(before, app.Name) &&
			!personHasApp(after, app.Name) {
			s.oidcEndPerson(after.ID, app.Name)
		}
	}
	if len(lost) > 0 {
		sessions, err := s.Store.SessionsOf(after.ID)
		if err == nil {
			hashes := make([]string, len(sessions))
			for i, se := range sessions {
				hashes[i] = se.Hash
			}
			for _, app := range lost {
				s.signins.lostApp(app, hashes...)
			}
		}
	}
}

// peopleRemoved tells every app, which deletes what's theirs.
func (s *Server) peopleRemoved(p store.Person) { s.feed.send(personEvent{Type: "removed", ID: p.UID}) }
