package api

import (
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"patai/console/internal/auth"
	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// personal is /_patai/ on every origin the node serves: the console's on 9443, each app's own port, and 443 whatever is
// in front (patai_docs notes/people.md, 3). patai-api serves it from the signed OS, never an app. It holds the one
// sign-in page and each person's own API, which the console's Account page and the phone app use.
//
// On an app's origin a flaw in the app runs with the browser's cookie, so there the cookie does only what's harmless:
// sign in, sign out, and say who's signed in. Everything else that's a person's own, their password, their devices and
// Connect phone, takes the console's origin, or a phone's token, which no page can send.
//
// app is the app whose origin it is, nil on the console's: its look dresses the sign-in page (lookOf).
func (s *Server) personal(console bool, app *workloads.AppManifest) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_patai/sign-in", s.signInPage)
	mux.HandleFunc("GET /_patai/sign-in/", s.signInPage)
	mux.HandleFunc("GET /_patai/api/look", s.lookOf(app))
	mux.HandleFunc("GET /_patai/look/mark.svg", s.markOf(app))
	mux.HandleFunc("GET /_patai/_next/", s.uiAsset)
	mux.HandleFunc("GET /_patai/api/health", s.health)
	mux.HandleFunc("POST /_patai/api/sign-in", s.openLogin(s.signInHere(console)))
	mux.HandleFunc("POST /_patai/api/pair", s.openLogin(s.pair))
	mux.HandleFunc("POST /_patai/api/sign-out", s.need(store.RoleMember, s.signOutHere))
	mux.HandleFunc("GET /_patai/api/me", s.need(store.RoleMember, s.me))
	mux.HandleFunc("GET /_patai/api/node", s.need(store.RoleMember, s.nodeForPhone))
	// A new password takes the current one, which a flaw in an app doesn't know, so the sign-in page sets it anywhere:
	// unless a set-up code signed a phone in, which only a phone's token does. A recovery code is an owner's sign-in.
	mux.HandleFunc("POST /_patai/api/password", s.need(store.RoleMember, s.ownPassword))
	mux.HandleFunc("POST /_patai/api/recover", s.open(s.recover))
	own := func(next authed) http.HandlerFunc { return s.need(store.RoleMember, s.ownOnly(console, next)) }
	mux.HandleFunc("PUT /_patai/api/me", own(s.renameSelf))
	mux.HandleFunc("GET /_patai/api/devices", own(s.ownDevices))
	mux.HandleFunc("DELETE /_patai/api/devices", own(s.signOutEverywhere))
	mux.HandleFunc("DELETE /_patai/api/devices/{id}", own(s.signOutOwnDevice))
	mux.HandleFunc("POST /_patai/api/connect", own(s.connectPhone))
	mux.HandleFunc("GET /_patai/api/activity", own(s.ownActivity))
	mux.HandleFunc("POST /_patai/api/recovery-codes", own(s.recoveryCodes))
	mux.HandleFunc("/_patai/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "not-found", "no such route")
	})
	return mux
}

// lookOf answers the sign-in page with the look of the app on this origin, or none: the console's is the node's own.
//
// On the console's origin, an upstream app's sign-in (oidc.go) names the app, whose look the page wears there: such an
// app's people never type the node's password on its own origin.
func (s *Server) lookOf(own *workloads.AppManifest) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		app := own
		if app == nil && r.URL.Query().Get("app") != "" {
			if named, err := workloads.ReadApp(s.AppsPath, r.URL.Query().Get("app")); err == nil && named.People != nil &&
				named.People.SignIn == workloads.SignInOIDC {
				app = named
			}
		}
		if app == nil || app.Look == nil {
			writeJSON(w, http.StatusOK, map[string]any{"look": nil})
			return
		}
		look := map[string]any{"title": app.Title, "line": app.Look.Line, "accent": app.Look.Accent,
			"background": app.Look.Background}
		if app.Look.Mark != "" {
			look["mark"] = "/_patai/look/mark.svg"
			if own == nil {
				look["mark"] = "/_patai/look/mark.svg?app=" + url.QueryEscape(app.Name)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"look": look})
	}
}

// markOf serves the app's mark, from its folder in the signed release. The page shows it as an image, where an SVG's
// script never runs, and the policy here refuses one anyway, opened on its own.
func (s *Server) markOf(own *workloads.AppManifest) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		app := own
		if app == nil && r.URL.Query().Get("app") != "" {
			if named, err := workloads.ReadApp(s.AppsPath, r.URL.Query().Get("app")); err == nil && named.People != nil &&
				named.People.SignIn == workloads.SignInOIDC {
				app = named
			}
		}
		if app == nil || app.Look == nil || app.Look.Mark == "" {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(filepath.Join(s.AppsPath, app.Name, filepath.Base(app.Look.Mark)))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "image/svg+xml")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		h.Set("Cache-Control", "no-cache")
		w.Write(data)
	}
}

// ownOnly lets a cookie through on the console's origin only; a phone's token anywhere.
func (s *Server) ownOnly(console bool, next authed) authed {
	return func(w http.ResponseWriter, r *http.Request, p *Principal) {
		if !console && r.Header.Get("Authorization") == "" {
			fail(w, http.StatusForbidden, "account", "open your account at the console's address")
			return
		}
		next(w, r, p)
	}
}

// signInPage is the console UI's sign-in page, the same on every origin.
func (s *Server) signInPage(w http.ResponseWriter, r *http.Request) {
	setPageHeaders(w)
	for _, path := range []string{"sign-in/index.html", "sign-in.html"} {
		if _, err := fs.Stat(s.UI, path); err == nil {
			http.ServeFileFS(w, r, s.UI, path)
			return
		}
	}
	http.NotFound(w, r)
}

// uiAsset is the console UI's files under /_patai/_next/, its asset prefix, so its pages work on an app's origin, whose
// own /_next/ is the app's.
func (s *Server) uiAsset(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/_patai/")
	if info, err := fs.Stat(s.UI, path); err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFileFS(w, r, s.UI, path)
}

func setPageHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; "+
		"style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
}

// health is open: the node's id, so a phone knows each address it has is the same node, its name, and the restore id,
// made at each restore, so a phone signed out by one can tell (patai_docs notes/people.md, 4).
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	restore, _ := s.Store.Meta("restore_id")
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "id": s.NodeID, "name": s.Hostname, "restore": restore})
}

// native is a request from a phone or a program rather than a page: no Origin and no cookie. It gets a token to keep.
func native(r *http.Request) bool {
	return r.Header.Get("Origin") == "" && r.Header.Get("Cookie") == ""
}

// signInHere is a password's sign-in on any origin. On an app's, the page may be the app's own (people.page), so an
// owner's recovery codes wait for the console's origin.
func (s *Server) signInHere(console bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body signInBody
		if !readJSON(w, r, &body) {
			return
		}
		p, ok := s.signIn(w, r, body, "password")
		if !ok {
			return
		}
		kind := kindBrowser
		if native(r) {
			kind = kindPhone
		}
		token, err := s.startSession(w, r, p, kind, "password", true, false)
		if err != nil {
			s.failStore(w, err)
			return
		}
		if kind == kindBrowser {
			token = ""
		}
		s.signedIn(w, p, token, false, console)
	}
}

// pair trades a Connect phone or set-up code for a phone's session, as its person.
func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code       string `json:"code"`
		DeviceName string `json:"device_name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if wait := s.tooSoon(source(r)); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		fail(w, http.StatusTooManyRequests, "too_many", "too many tries; wait and try again")
		return
	}
	invalid := func() {
		a := s.accountEntry(r)
		a.Action, a.Target, a.Result = "sign-in", "code", "invalid code"
		s.Store.AddAudit(a)
		fail(w, http.StatusBadRequest, "invalid_code", "That code has expired or been used. Show a new one.")
	}
	cd, ok := s.spendCode(strings.TrimSpace(body.Code))
	if !ok {
		invalid()
		return
	}
	p, err := s.Store.PersonByID(cd.userID)
	if err != nil {
		invalid()
		return
	}
	how := "connect code"
	if cd.setup {
		how = "set-up code"
	}
	token, err := s.startSession(w, r, p, kindPhone, how, false, cd.setup)
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.signedIn(w, p, token, cd.setup, false)
}

func (s *Server) signOutHere(w http.ResponseWriter, r *http.Request, p *Principal) {
	s.signOut(w, r, p)
	w.WriteHeader(http.StatusNoContent)
}

// me is the person signed in, as their Account and the phone app show them.
func (s *Server) me(w http.ResponseWriter, r *http.Request, p *Principal) {
	if p.Kind != "session" {
		fail(w, http.StatusForbidden, "forbidden", "a token is nobody")
		return
	}
	person, err := s.Store.PersonByID(p.UserID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"person": person, "must_change_password": person.MustChange,
		"runs_node": p.Ran, "device": p.Device, "session": p.SessionID,
		"apps": s.appsWithPeople(),
		"recovery_codes_waiting": person.Role == store.RoleOwner && p.SessionKind == kindBrowser &&
			!s.Store.HadRecoveryCodes(person.UID)})
}

// nodeForPhone is what a Connect phone code says of the node, for a phone already signed in: its id, name, keys and
// the addresses to try, so a phone learns a node key made since, or a new address, without another code.
func (s *Server) nodeForPhone(w http.ResponseWriter, r *http.Request, p *Principal) {
	info, err := s.nodeDetails(r.Context())
	if err != nil {
		fail(w, http.StatusBadGateway, "node_failed", "can't say now")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": info.ID, "name": info.Name, "fingerprint": info.Fingerprint,
		"keys": info.Keys, "urls": info.URLs()})
}

func (s *Server) renameSelf(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		fail(w, http.StatusBadRequest, "bad-name", "a name is up to 100 characters")
		return
	}
	a := s.accountEntry(r)
	a.Actor, a.Action, a.Device, a.Session, a.Result = p.Actor(), "person-rename", p.Device, store.ShortID(p.Session), "ok"
	before, _ := s.Store.PersonByID(p.UserID)
	person, err := s.Store.Rename(p.UID, name, a)
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.peopleChanged(before, person)
	writeJSON(w, http.StatusOK, person)
}

// ownPassword is a person's new password. They give their current one, unless a set-up code signed this phone in, when
// nobody knows it. Their other devices are signed out.
func (s *Server) ownPassword(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if !(p.Setup && r.Header.Get("Authorization") != "") && !s.confirmPassword(w, p, body.Current) {
		return
	}
	if err := auth.CheckStrength(body.Password); err != nil {
		fail(w, http.StatusBadRequest, "weak-password", err.Error())
		return
	}
	a := s.accountEntry(r)
	a.Actor, a.Person, a.Action, a.Device, a.Session, a.Result = p.Actor(), p.UID, "password-change", p.Device,
		store.ShortID(p.Session), "ok"
	if err := s.Store.SetPassword(p.UserID, auth.HashPassword(body.Password), a); err != nil {
		s.failStore(w, err)
		return
	}
	if p.Setup {
		s.Store.SetupDone(p.Session)
	}
	out := s.accountEntry(r)
	out.Actor, out.Person, out.Action, out.Target, out.Result = p.Actor(), p.UID, "sign-out", "new password", "ok"
	ended, err := s.Store.EndSessionsOf(p.UserID, p.Session, out)
	if err == nil {
		s.signins.ended(ended...)
		s.oidcEverywhere(p.UID, false, "")
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) ownDevices(w http.ResponseWriter, r *http.Request, p *Principal) {
	list, err := s.devicesOf(p.UserID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": list, "this": p.SessionID})
}

func (s *Server) signOutOwnDevice(w http.ResponseWriter, r *http.Request, p *Principal) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad-request", "that id isn't a number")
		return
	}
	a := s.accountEntry(r)
	a.Actor, a.Person, a.Action, a.Target, a.Device, a.Session, a.Result = p.Actor(), p.UID, "sign-out", "from devices",
		p.Device, store.ShortID(p.Session), "ok"
	hash, err := s.Store.EndSessionByID(p.UserID, id, a)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "not-found", "no such device")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.signins.ended(hash)
	if hash == p.Session {
		clearSession(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

// signOutEverywhere ends every session of the person's, this one too, or with ?others=true every one but this, which a
// phone uses, as a 401 of its own making would look like any other.
func (s *Server) signOutEverywhere(w http.ResponseWriter, r *http.Request, p *Principal) {
	others := r.URL.Query().Get("others") == "true"
	keep, target := "", "everywhere"
	if others {
		keep, target = p.Session, "everywhere else"
	}
	a := s.accountEntry(r)
	a.Actor, a.Person, a.Action, a.Target, a.Device, a.Session, a.Result = p.Actor(), p.UID, "sign-out", target,
		p.Device, store.ShortID(p.Session), "ok"
	ended, err := s.Store.EndSessionsOf(p.UserID, keep, a)
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.signins.ended(ended...)
	s.oidcEverywhere(p.UID, false, "")
	if !others {
		clearSession(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

// connectPhone shows a code that signs a phone in as the person who shows it.
func (s *Server) connectPhone(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, err := s.Store.PersonByID(p.UserID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	code, err := s.newCode(r, person, false)
	if err != nil {
		fail(w, http.StatusBadGateway, "node_failed", "Can't show a code now.")
		return
	}
	a := s.accountEntry(r)
	a.Actor, a.Person, a.Action, a.Target, a.Device, a.Session, a.Result = p.Actor(), p.UID, "code", "connect shown",
		p.Device, store.ShortID(p.Session), "ok"
	s.Store.AddAudit(a)
	writeJSON(w, http.StatusCreated, code)
}

// ownActivity is what the trail holds about the person, so they see what owners see about them: their sign-ins,
// refusals on their name, sign-outs, resets and codes.
func (s *Server) ownActivity(w http.ResponseWriter, r *http.Request, p *Principal) {
	f := auditFilter(r)
	list, err := s.Store.Audits(store.AuditFilter{Kind: store.KindAccount, Person: p.UID, Before: f.Before, Limit: f.Limit})
	if err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
