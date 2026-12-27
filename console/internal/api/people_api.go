package api

import (
	"crypto/rand"
	"errors"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"patai/console/internal/auth"
	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// The People page (patai_docs notes/people.md, 1): an owner adds people, gives them apps, makes them owners or members,
// resets their passwords, shows a set-up code for their phone, sees and signs out their devices, and removes them. Never
// anything inside an app: nothing here reads a chat, a photo or a file.

// makePassword is a password made for someone, to read out or copy: three groups of four letters and digits that can't
// be taken for one another, about 59 bits. They change it at their first sign-in.
func makePassword() string {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	var b strings.Builder
	for i := range 12 {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}
		b.WriteByte(alphabet[n.Int64()])
	}
	return b.String()
}

// unusablePassword is the hash of a password nobody knows, for someone whose phone a set-up code signs in, until they
// choose one.
func unusablePassword() string { return auth.HashPassword(auth.NewToken()) }

// appEntry is an app a person can have: Port is where its pages are, at every name the node has, and Icon its picture
// for the grid. On says its pages are there now, in GET /_patai/api/me only.
type appEntry struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Port  string `json:"port,omitempty"`
	Icon  string `json:"icon,omitempty"`
	On    bool   `json:"on"`
}

// appsWithPeople are the apps an owner can give someone: those whose manifest says how people sign in, and the AI API,
// whose people may later make keys of their own.
func (s *Server) appsWithPeople() []appEntry {
	list := []appEntry{}
	for _, app := range workloads.ReadApps(s.AppsPath) {
		if app.People == nil && app.Name != "ai-api" {
			continue
		}
		entry := appEntry{Name: app.Name, Title: app.Title}
		if entry.Title == "" {
			entry.Title = app.Name
		}
		if app.UI != nil && app.UI.Port > 0 {
			entry.Port = strconv.Itoa(app.UI.Port)
			if app.Icon != "" {
				entry.Icon = "/_patai/apps/" + app.Name + "/icon.svg"
			}
		}
		list = append(list, entry)
	}
	return list
}

func (s *Server) knownApps(apps []string) bool {
	known := s.appsWithPeople()
	for _, app := range apps {
		if !slices.ContainsFunc(known, func(k appEntry) bool { return k.Name == app }) {
			return false
		}
	}
	return true
}

func validDisplayName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && utf8.RuneCountInString(name) <= 100 && !strings.ContainsAny(name, "\x00\n\r")
}

func (s *Server) listPeople(w http.ResponseWriter, r *http.Request, p *Principal) {
	people, err := s.Store.People()
	if err != nil {
		s.failStore(w, err)
		return
	}
	// Each one's two-step sign-in, for owners: whether their authenticator is on, and how many passkeys they have.
	two := map[string]map[string]any{}
	for _, person := range people {
		keys, err := s.Store.PasskeysOf(person.ID)
		if err != nil {
			s.failStore(w, err)
			return
		}
		two[person.UID] = map[string]any{"authenticator": s.hasCodes(person), "passkeys": len(keys)}
	}
	writeJSON(w, http.StatusOK, map[string]any{"people": people, "apps": s.appsWithPeople(), "two_step": two,
		"required": s.Store.TwoStepRequired()})
}

// personFor is the person a path names, or a 404.
func (s *Server) personFor(w http.ResponseWriter, r *http.Request) (store.Person, bool) {
	person, err := s.Store.PersonByUID(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "not-found", "no such person")
		return person, false
	}
	if err != nil {
		s.failStore(w, err)
		return person, false
	}
	return person, true
}

// ownerEntry is a trail entry for something an owner did to someone.
func (s *Server) ownerEntry(r *http.Request, p *Principal, action, target string) store.Audit {
	a := s.accountEntry(r)
	a.Actor, a.Action, a.Target, a.Device, a.Session, a.App, a.Result = p.Actor(), action, target, p.Device,
		store.ShortID(p.Session), "console", "ok"
	return a
}

func (s *Server) addPerson(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		Username        string   `json:"username"`
		Name            string   `json:"name"`
		Role            string   `json:"role"`
		Apps            []string `json:"apps"`
		Setup           bool     `json:"setup"`
		CurrentPassword string   `json:"current_password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	username := strings.ToLower(strings.TrimSpace(body.Username))
	if !userName.MatchString(username) {
		fail(w, http.StatusBadRequest, "bad-name", "use lower case letters, numbers and . _ -")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = username
	}
	if !validDisplayName(name) {
		fail(w, http.StatusBadRequest, "bad-name", "a name is up to 100 characters")
		return
	}
	if body.Role != store.RoleOwner && body.Role != store.RoleMember {
		fail(w, http.StatusBadRequest, "bad-role", "owner or member")
		return
	}
	if !s.knownApps(body.Apps) {
		fail(w, http.StatusBadRequest, "bad-app", "no such app")
		return
	}
	password := makePassword()
	hash := auth.HashPassword(password)
	if body.Setup {
		hash = unusablePassword()
	}
	person, err := s.Store.AddPerson(store.NewPerson{Username: username, Name: name, Role: body.Role, Apps: body.Apps,
		MustChange: true}, hash, s.ownerEntry(r, p, "person-add", body.Role))
	if errors.Is(err, store.ErrExists) {
		fail(w, http.StatusConflict, "taken", "that username is taken")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.peopleAdded(person)
	out := map[string]any{"person": person}
	if body.Setup {
		code, err := s.newCode(r, person, true)
		if err != nil {
			fail(w, http.StatusBadGateway, "node", "can't show a code now")
			return
		}
		s.Store.AddAudit(s.ownerEntry(r, p, "code", "set-up shown"))
		out["setup"] = code
	} else {
		out["password"] = password
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) changePerson(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, ok := s.personFor(w, r)
	if !ok {
		return
	}
	var body struct {
		Name            *string   `json:"name"`
		Role            *string   `json:"role"`
		Apps            *[]string `json:"apps"`
		CurrentPassword string    `json:"current_password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Role != nil && *body.Role != person.Role {
		if !s.confirmPassword(w, p, body.CurrentPassword) {
			return
		}
		if *body.Role != store.RoleOwner && *body.Role != store.RoleMember {
			fail(w, http.StatusBadRequest, "bad-role", "owner or member")
			return
		}
		changed, err := s.Store.SetRole(person.UID, *body.Role, s.ownerEntry(r, p, "person-role", *body.Role))
		if errors.Is(err, store.ErrLastOwner) {
			fail(w, http.StatusConflict, "last-owner", "there has to be an owner")
			return
		}
		if err != nil {
			s.failStore(w, err)
			return
		}
		s.peopleChanged(person, changed)
		person = changed
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) != person.Name {
		if !validDisplayName(*body.Name) {
			fail(w, http.StatusBadRequest, "bad-name", "a name is up to 100 characters")
			return
		}
		changed, err := s.Store.Rename(person.UID, strings.TrimSpace(*body.Name), s.ownerEntry(r, p, "person-rename", ""))
		if err != nil {
			s.failStore(w, err)
			return
		}
		s.peopleChanged(person, changed)
		person = changed
	}
	if body.Apps != nil {
		if !s.knownApps(*body.Apps) {
			fail(w, http.StatusBadRequest, "bad-app", "no such app")
			return
		}
		changed, err := s.Store.SetApps(person.UID, *body.Apps, s.ownerEntry(r, p, "person-apps", strings.Join(*body.Apps, ",")))
		if err != nil {
			s.failStore(w, err)
			return
		}
		s.peopleChanged(person, changed)
		person = changed
	}
	writeJSON(w, http.StatusOK, person)
}

// resetPassword is a password made for someone who forgot theirs, shown once. They're signed out everywhere and change
// it at their next sign-in.
func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, ok := s.personFor(w, r)
	if !ok {
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	password := makePassword()
	changed, ended, err := s.Store.ResetPassword(person.UID, auth.HashPassword(password), s.ownerEntry(r, p, "password-reset", ""))
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.accountChanged(person, changePasswordReset, "", true)
	s.signins.ended(ended...)
	s.oidcEverywhere(person.UID, false, "")
	writeJSON(w, http.StatusOK, map[string]any{"person": changed, "password": password})
}

// setupCode resets someone's password to one nobody knows, signing them out everywhere first, and shows a code their
// phone scans to sign in and choose a new one. It gives an owner no more than a reset does, and the person notices.
func (s *Server) setupCode(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, ok := s.personFor(w, r)
	if !ok {
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	changed, ended, err := s.Store.ResetPassword(person.UID, unusablePassword(), s.ownerEntry(r, p, "password-reset", "set-up code"))
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.accountChanged(person, changePasswordReset, "", true)
	s.signins.ended(ended...)
	s.oidcEverywhere(person.UID, false, "")
	code, err := s.newCode(r, changed, true)
	if err != nil {
		fail(w, http.StatusBadGateway, "node", "can't show a code now")
		return
	}
	a := s.ownerEntry(r, p, "code", "set-up shown")
	a.Person = person.UID
	s.Store.AddAudit(a)
	writeJSON(w, http.StatusOK, map[string]any{"person": changed, "setup": code})
}

// removePerson takes someone off the node: signed out everywhere at once, then each app deletes what's theirs when it
// hears (appgateway.go, people events). The owner types their username to confirm.
func (s *Server) removePerson(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, ok := s.personFor(w, r)
	if !ok {
		return
	}
	var body struct {
		Username        string `json:"username"`
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if person.UID == p.UID {
		fail(w, http.StatusConflict, "yourself", "you can't remove yourself")
		return
	}
	if strings.ToLower(strings.TrimSpace(body.Username)) != person.Username {
		fail(w, http.StatusBadRequest, "confirm", "type their username to remove them")
		return
	}
	if !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	ended, err := s.Store.RemovePerson(person.UID, s.ownerEntry(r, p, "person-remove", ""))
	if errors.Is(err, store.ErrLastOwner) {
		fail(w, http.StatusConflict, "last-owner", "there has to be an owner")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.signins.ended(ended...)
	s.oidcEverywhere(person.UID, true, "")
	s.forgetCodes(person.ID)
	s.peopleRemoved(person)
	w.WriteHeader(http.StatusNoContent)
}

// device is a session as Devices shows it, its last use as the console knows it now.
func (s *Server) devicesOf(id int64) ([]store.Session, error) {
	list, err := s.Store.SessionsOf(id)
	if err != nil {
		return nil, err
	}
	// What memory holds that isn't written yet, every 10 minutes: Devices says which apps a session used from its first
	// request to them.
	for i := range list {
		used, apps := s.signins.unwritten(list[i].Hash)
		if used > list[i].UsedAt {
			list[i].UsedAt = used
		}
		for _, app := range apps {
			if !slices.Contains(list[i].Apps, app) {
				list[i].Apps = append(list[i].Apps, app)
			}
		}
		slices.Sort(list[i].Apps)
	}
	return list, nil
}

func (s *Server) personDevices(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, ok := s.personFor(w, r)
	if !ok {
		return
	}
	list, err := s.devicesOf(person.ID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) signOutDevice(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, ok := s.personFor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("device"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad-request", "that id isn't a number")
		return
	}
	a := s.ownerEntry(r, p, "sign-out", "by an owner")
	a.Person = person.UID
	if list, err := s.Store.SessionsOf(person.ID); err == nil {
		for _, se := range list {
			if se.ID == id {
				a.Target += ": " + se.Device
			}
		}
	}
	hash, err := s.Store.EndSessionByID(person.ID, id, a)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "not-found", "no such device")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.signins.ended(hash)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) signOutPerson(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, ok := s.personFor(w, r)
	if !ok {
		return
	}
	a := s.ownerEntry(r, p, "sign-out", "everywhere, by an owner")
	a.Person = person.UID
	keep := ""
	if person.UID == p.UID {
		keep = p.Session
	}
	ended, err := s.Store.EndSessionsOf(person.ID, keep, a)
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.signins.ended(ended...)
	s.oidcEverywhere(person.UID, false, "")
	w.WriteHeader(http.StatusNoContent)
}
