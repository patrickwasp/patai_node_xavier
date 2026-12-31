package api

import (
	"slices"
	"sync"

	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// What apps hear of people (patai_docs notes/people.md, 2): someone added with the app, changed, given it, losing it, or
// removed from the node; and a session that ended, however it ended, by the short id its assertions carry (`sid`), so an
// app stops what it does for that session alone, such as a browser's notifications; and what changed of someone's
// account that they should hear of (accountChanged), for an app that can tell them away from the node. Apps with people
// follow these on the gateway for apps, and check those they know at start, so one that was off hears of a removal then.
// `node` is no one's: a problem of the node's own (node_events.go).
type personEvent struct {
	Type     string `json:"type"` // added, changed, got_app, lost_app, removed, signed_out, account or node
	ID       string `json:"id"`
	Sid      string `json:"sid,omitempty"`
	Username string `json:"username,omitempty"`
	Name     string `json:"name,omitempty"`
	Role     string `json:"role,omitempty"`
	App      string `json:"app,omitempty"`
	// An account event's: what changed, on which device, as Devices names it, and whether an owner did it for them,
	// whose device it then doesn't say.
	Change  string `json:"change,omitempty"`
	Device  string `json:"device,omitempty"`
	ByOwner bool   `json:"by_owner,omitempty"`
	// A node event's: update, backup or disk, with the release that wasn't installed or how full the disk is.
	Problem string `json:"problem,omitempty"`
	Version string `json:"version,omitempty"`
	Percent int    `json:"percent,omitempty"`
}

// What an account event says changed.
const (
	changeSignedIn      = "signed_in"
	changeRecoveryCode  = "recovery_code"
	changePasswordReset = "password_reset"
	changeTwoStepOff    = "two_step_off"
)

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

// send gives an event to the apps it's for, every app's with none named, and says how many streams took it.
func (f *peopleFeed) send(e personEvent, apps ...string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	took := 0
	for ch, app := range f.subs {
		if len(apps) > 0 && !slices.Contains(apps, app) {
			continue
		}
		e := e
		e.App = app
		select {
		case ch <- e:
			took++
		default:
			// A stream that can't keep up is closed, and its app checks everyone when it comes back.
			close(ch)
			delete(f.subs, ch)
		}
	}
	return took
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

// accountChanged tells the apps someone has of a sign-in, a recovery code used, a password reset or two-step sign-in
// turned off, so they hear of one that wasn't them. A change that ends their sessions is told before those end: an app
// that notifies devices drops each with its session. Nothing keeps it for an app that isn't listening; the trail has it.
func (s *Server) accountChanged(p store.Person, change, device string, byOwner bool) {
	apps := s.appsOf(p)
	if len(apps) == 0 {
		return
	}
	if byOwner {
		device = ""
	}
	s.feed.send(personEvent{Type: "account", ID: p.UID, Change: change, Device: device, ByOwner: byOwner}, apps...)
}

// peopleSignedOut tells every app with people of each session that ended, after it's gone: by its sid alone, which says
// nothing of whose it was to an app that never saw it.
func (s *Server) peopleSignedOut(hashes []string) {
	for _, hash := range hashes {
		s.feed.send(personEvent{Type: "signed_out", Sid: store.ShortID(hash)})
	}
}

// sessionsEnded hears of every session that ended: back-channel logout for upstream apps, and an event for apps with
// people.
func (s *Server) sessionsEnded(hashes []string) {
	s.peopleSignedOut(hashes)
	s.oidcSessionsEnded(hashes)
}
