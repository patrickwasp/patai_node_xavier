package api

import (
	"errors"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"patai/console/internal/auth"
	"patai/console/internal/store"
)

const sessionCookie = "__Host-patai-session"
const recoveryCodes = 8

// A username: lower case, letters, digits, and . _ -, up to 64 (patai_docs notes/people.md, 1). Sign-in forgives case.
var userName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// setSession is the node's cookie: that name only, every port of it, so signing in on one port signs the browser in on
// all of them; Lax, so a link from elsewhere opens signed in. No app sees it: the proxy takes it off (appgateway.go).
func (s *Server) setSession(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode})
}

func clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", Secure: true, HttpOnly: true, MaxAge: -1,
		SameSite: http.SameSiteLaxMode})
}

// makeRecoveryCodes gives an owner their codes, once: meta keeps who was given them.
func (s *Server) makeRecoveryCodes(p store.Person) ([]string, bool) {
	plain, hashes := newRecoveryCodes()
	if s.Store.SetRecoveryCodes(p.ID, hashes) != nil || s.Store.MarkRecoveryCodes(p.UID) != nil {
		return nil, false
	}
	return plain, true
}

func newRecoveryCodes() (plain, hashes []string) {
	plain = make([]string, recoveryCodes)
	hashes = make([]string, recoveryCodes)
	for i := range plain {
		plain[i] = auth.NewCode()
		hashes[i] = auth.HashSecret(plain[i])
	}
	return plain, hashes
}

// claim makes the first owner. The code proves someone can see the unit or holds its card. It's used
// up by the same step that creates the owner: the store's transaction decides who won, and the file
// goes after, so a crash in between leaves a claimed unit with a stale file, which is ignored.
func (s *Server) claim(w http.ResponseWriter, r *http.Request) {
	// Zone is the browser's time zone, which the node's days turn at until an owner changes it.
	var body struct{ Code, Name, Password, Zone string }
	if !readJSON(w, r, &body) {
		return
	}
	if !s.throttle.Allow("claim") {
		fail(w, http.StatusTooManyRequests, "throttled", "too many attempts; wait and try again")
		return
	}
	want := s.ClaimCode()
	if s.State() != "unclaimed" || want == "" {
		fail(w, http.StatusConflict, "not-claimable", "this node can't be claimed")
		return
	}
	if !auth.SameCode(want, auth.NormalizeCode(body.Code)) {
		s.throttle.Fail("claim")
		s.Store.AddAudit(s.audit(r, "-", "claim", "", "wrong code"))
		fail(w, http.StatusForbidden, "bad-code", "that code isn't right")
		return
	}
	name := strings.ToLower(strings.TrimSpace(body.Name))
	if !userName.MatchString(name) {
		fail(w, http.StatusBadRequest, "bad-name", "use lower case letters, numbers and . _ -")
		return
	}
	if err := auth.CheckStrength(body.Password); err != nil {
		fail(w, http.StatusBadRequest, "weak-password", err.Error())
		return
	}
	plain, hashes := newRecoveryCodes()
	_, err := s.Store.Claim(name, auth.HashPassword(body.Password), hashes, s.audit(r, "", "claim", s.Hostname, "ok"))
	if errors.Is(err, store.ErrClaimed) {
		fail(w, http.StatusConflict, "not-claimable", "this node can't be claimed")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	os.Remove(s.ClaimPath)
	s.throttle.Reset("claim")
	if body.Zone != "" {
		if zone, err := s.Store.SetZone(body.Zone, s.audit(r, "", "zone", body.Zone, "ok")); err == nil {
			s.zone.Store(zone)
		}
	}
	p, err := s.Store.PersonByUsername(name)
	if err != nil {
		s.failStore(w, err)
		return
	}
	if _, err := s.startSession(w, r, p, kindBrowser, "claim", false); err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"person": p, "recovery_codes": plain})
}

// signInBody is a sign-in: a username and password, or a recovery code with a new password for an owner.
type signInBody struct {
	Username string `json:"username"`
	Name     string `json:"name"` // what the console's API called it before
	Password string `json:"password"`
	// Code is an authenticator's, for the console's own sign-in, which scripts use, in the same request.
	Code string `json:"code"`
}

// signIn checks a username and password, with the throttle, and writes a refusal to the trail. A name that isn't
// anyone's is written as "unknown name", never as typed: it may be a password typed into the wrong box.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request, body signInBody, how string) (store.Person, bool) {
	username := strings.ToLower(strings.TrimSpace(body.Username))
	if username == "" {
		username = strings.ToLower(strings.TrimSpace(body.Name))
	}
	key := "login:" + source(r) + ":" + username
	refuse := func(p store.Person, why string) {
		a := s.accountEntry(r)
		a.Action, a.Target, a.Result = "sign-in", how, why
		if p.UID != "" {
			a.Actor, a.Person = "person:"+p.UID, p.UID
		}
		s.Store.AddAudit(a)
	}
	if !s.throttle.Allow(key) {
		p, _ := s.Store.PersonByUsername(username)
		refuse(p, "throttled")
		fail(w, http.StatusTooManyRequests, "throttled", "too many attempts; wait and try again")
		return store.Person{}, false
	}
	p, err := s.Store.PersonByUsername(username)
	if errors.Is(err, store.ErrNotFound) {
		auth.BurnPasswordCheck(body.Password)
		s.throttle.Fail(key)
		refuse(store.Person{}, "unknown name")
		fail(w, http.StatusUnauthorized, "bad-login", "wrong name or password")
		return store.Person{}, false
	}
	if err != nil {
		s.failStore(w, err)
		return store.Person{}, false
	}
	if !auth.CheckPassword(p.PasswordHash, body.Password) {
		s.throttle.Fail(key)
		refuse(p, "wrong password")
		fail(w, http.StatusUnauthorized, "bad-login", "wrong name or password")
		return store.Person{}, false
	}
	s.throttle.Reset(key)
	return p, true
}

// signedIn answers a sign-in: who it is, whether they must choose a password, and an owner's recovery codes the first
// time they sign in as one in a browser, shown once by the node's sign-in page, which is only at the node's own address
// (patai_docs notes/app-sign-in.md, decision 13). A phone gets its token and no codes: its app doesn't show them, so
// they wait for the owner's first sign-in in a browser. setup says a set-up code signed the phone in, so its app asks
// for a password with no current one.
func (s *Server) signedIn(w http.ResponseWriter, p store.Person, token string, setup bool) {
	s.signedInWith(w, p, token, setup, nil)
}

// signedInWith is signedIn with more to say: how many wrong codes came since the person last signed in. Where owners
// require two-step sign-in of them and they haven't it, it says so, and a browser sets it up before anything else.
func (s *Server) signedInWith(w http.ResponseWriter, p store.Person, token string, setup bool, more map[string]any) {
	out := map[string]any{"person": p, "must_change_password": p.MustChange}
	for k, v := range more {
		out[k] = v
	}
	if s.setupNeeded(p) {
		out["two_step_setup"] = true
	}
	if setup {
		out["setup"] = true
	}
	if token == "" && p.Role == store.RoleOwner && !s.Store.HadRecoveryCodes(p.UID) {
		if plain, ok := s.makeRecoveryCodes(p); ok {
			out["recovery_codes"] = plain
		}
	}
	if left, err := s.Store.RecoveryCodesLeft(p.ID); err == nil && p.Role == store.RoleOwner {
		out["recovery_codes_left"] = left
	}
	if token != "" {
		out["token"] = token
	}
	writeJSON(w, http.StatusOK, out)
}

// login is the console's sign-in, the node's (personal.go), at its old address for scripts.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body signInBody
	if !readJSON(w, r, &body) {
		return
	}
	p, ok := s.signIn(w, r, body, "password")
	if !ok {
		return
	}
	on, err := s.codesOf(p)
	if err != nil {
		noKey(w)
		return
	}
	if on {
		if body.Code == "" {
			fail(w, http.StatusUnauthorized, "second-step", "send the code from your authenticator too")
			return
		}
		if s.waiting(w, p) {
			return
		}
		right, _, err := s.checkCode(r.Context(), p, nil, body.Code, "")
		if err != nil {
			noKey(w)
			return
		}
		if !right {
			s.wrongCode(w, r, p, "code")
			return
		}
		s.finishSignIn(w, r, p, kindBrowser, "password and code")
		return
	}
	if _, err := s.startSession(w, r, p, kindBrowser, "password", false); err != nil {
		s.failStore(w, err)
		return
	}
	s.signedIn(w, p, "", false)
}

func (s *Server) whoami(w http.ResponseWriter, r *http.Request, p *Principal) {
	writeJSON(w, http.StatusOK, map[string]any{"name": p.Name, "username": p.Name, "id": p.UID, "display_name": p.Display,
		"role": p.Role, "kind": p.Kind, "must_change_password": p.MustChange, "two_step_setup": p.TwoStepSetup})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, p *Principal) {
	s.signOut(w, r, p)
	w.WriteHeader(http.StatusNoContent)
}

// signOut ends the caller's own session.
func (s *Server) signOut(w http.ResponseWriter, r *http.Request, p *Principal) {
	if p.Kind == "session" {
		a := s.accountEntry(r)
		a.Actor, a.Person, a.Action, a.Target, a.Device, a.Session, a.Result = p.Actor(), p.UID, "sign-out", "self",
			p.Device, store.ShortID(p.Session), "ok"
		s.Store.EndSession(p.Session, a)
		s.signins.ended(p.Session)
	}
	clearSession(w)
}

// recover sets a new password with a recovery code and signs the browser in. Where the person's authenticator is on it
// takes the authenticator's code too, or a second recovery code for a lost phone (patai_docs notes/two-step.md, 2): a
// code alone would let whoever had one take the account. It ends the person's sessions, because whoever was signed in
// may be why they're here.
func (s *Server) recover(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name              string
		Username          string
		Code              string
		Password          string
		AuthenticatorCode string `json:"authenticator_code"`
		SecondCode        string `json:"second_code"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if !s.throttle.Allow("recover") {
		fail(w, http.StatusTooManyRequests, "throttled", "too many attempts; wait and try again")
		return
	}
	if err := auth.CheckStrength(body.Password); err != nil {
		fail(w, http.StatusBadRequest, "weak-password", err.Error())
		return
	}
	name := strings.ToLower(strings.TrimSpace(body.Username + body.Name))
	person, _ := s.Store.PersonByUsername(name)
	a := s.accountEntry(r)
	a.Action, a.Target = "sign-in", "recovery code"
	if person.UID != "" {
		a.Actor, a.Person = "person:"+person.UID, person.UID
	}
	refuse := func() {
		s.throttle.Fail("recover")
		a.Result = "wrong code"
		s.Store.AddAudit(a)
		fail(w, http.StatusForbidden, "bad-code", "that name or code isn't right")
	}
	hash := auth.HashSecret(auth.NormalizeCode(body.Code))
	if person.UID == "" {
		refuse()
		return
	}
	if has, err := s.Store.HasRecoveryCode(person.ID, hash); err != nil {
		s.failStore(w, err)
		return
	} else if !has {
		refuse()
		return
	}
	hashes, how := []string{hash}, howRecoveryCode
	if on, err := s.codesOf(person); on || err != nil {
		switch {
		case body.SecondCode != "":
			if s.waiting(w, person) {
				return
			}
			second := auth.HashSecret(auth.NormalizeCode(body.SecondCode))
			if second == hash {
				s.wrongCode(w, r, person, "recovery code")
				return
			}
			hashes, how = append(hashes, second), howRecoveryCodes
			a.Target = "recovery codes"
		case body.AuthenticatorCode != "":
			if err != nil {
				noKey(w)
				return
			}
			if s.waiting(w, person) {
				return
			}
			right, _, err := s.checkCode(r.Context(), person, nil, body.AuthenticatorCode, "")
			if err != nil {
				noKey(w)
				return
			}
			if !right {
				s.wrongCode(w, r, person, "code")
				return
			}
			how = howRecoveryAndCode
			a.Target = "recovery code and code"
		default:
			fail(w, http.StatusUnauthorized, "second-step", "send the code from your authenticator too, or a second recovery code")
			return
		}
	}
	before, _ := s.Store.SessionsOf(person.ID)
	a.Result = "ok"
	_, err := s.Store.Recover(name, hashes, auth.HashPassword(body.Password), a)
	if errors.Is(err, store.ErrNotFound) {
		// The first code was there a moment ago: the second isn't theirs.
		s.wrongCode(w, r, person, "recovery code")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.accountChanged(person, changeRecoveryCode, a.Device, false)
	for _, se := range before {
		s.signins.ended(se.Hash)
	}
	p, err := s.Store.PersonByUID(person.UID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.finishSignIn(w, r, p, kindBrowser, how)
}

// confirmPassword is the fresh password a sensitive action asks for. A token has none, and can't reach
// these: they're all owner actions, and tokens stop at operator.
func (s *Server) confirmPassword(w http.ResponseWriter, p *Principal, password string) bool {
	u, err := s.Store.UserByID(p.UserID)
	if err != nil {
		s.failStore(w, err)
		return false
	}
	key := "confirm:" + p.Name
	if !s.throttle.Allow(key) {
		fail(w, http.StatusTooManyRequests, "throttled", "too many attempts; wait and try again")
		return false
	}
	if !auth.CheckPassword(u.PasswordHash, password) {
		s.throttle.Fail(key)
		fail(w, http.StatusForbidden, "bad-password", "that password isn't right")
		return false
	}
	s.throttle.Reset(key)
	return true
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request, p *Principal) {
	tokens, err := s.Store.Tokens()
	if err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tokens)
}

var tokenScopes = map[string]bool{"viewer": true, "operator": true, scopeAudit: true}

// createToken shows the token once; only its hash is kept. It's never an owner: a token can't manage
// the unit, so a leaked one can't lock its owner out. An audit token reads the trail and people's devices for an owner's
// programs and agents, and changes nothing (patai_docs notes/people.md, 10).
func (s *Server) createToken(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		Name            string `json:"name"`
		Scope           string `json:"scope"`
		ExpiresDays     int    `json:"expires_days"`
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	if !userName.MatchString(body.Name) || !tokenScopes[body.Scope] {
		fail(w, http.StatusBadRequest, "bad-name", "give it a name and a scope of viewer, operator or audit")
		return
	}
	if body.ExpiresDays < 0 {
		fail(w, http.StatusBadRequest, "bad-days", "days can't be less than 0")
		return
	}
	t := store.Token{Name: body.Name, Scope: body.Scope, CreatedBy: p.Name}
	// An audit token reads everyone's sign-ins, devices and addresses, so it runs out unless an owner says otherwise.
	if body.Scope == scopeAudit && body.ExpiresDays == 0 {
		body.ExpiresDays = 90
	}
	if body.ExpiresDays > 0 {
		at := time.Now().UTC().Add(time.Duration(body.ExpiresDays) * 24 * time.Hour).Format(time.RFC3339)
		t.ExpiresAt = &at
	}
	plain := auth.NewToken()
	created, err := s.Store.CreateToken(t, auth.HashSecret(plain), s.audit(r, p.Actor(), "create-token", body.Name+" ("+body.Scope+")", "ok"))
	if errors.Is(err, store.ErrExists) {
		fail(w, http.StatusConflict, "exists", "that name is in use")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": created, "secret": plain})
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request, p *Principal) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := s.Store.DeleteToken(id, s.audit(r, p.Actor(), "delete-token", strconv.FormatInt(id, 10), "ok"))
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "not-found", "no such token")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	// Anything it had open stops now: an event stream.
	s.streams.closeFor(tokenStreams(id))
	w.WriteHeader(http.StatusNoContent)
}
