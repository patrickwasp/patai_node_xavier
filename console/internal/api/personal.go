package api

import (
	"errors"
	"io/fs"
	"net"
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

// personal is /_patai/ on every origin the node serves: its own address, https://<name>.local/ on 443, and each app's
// own port (patai_docs notes/app-sign-in.md, 6). patai-api serves it from the signed OS, never an app.
//
// The node's address has the one sign-in page, the same for every app (decision 13), and the only routes that take a
// password or a code: an app's origin sends its sign-in page there, with the app and where to come back to, so no app's
// page or code ever sees a password. On an app's origin a flaw in the app runs with the browser's cookie, so there the
// cookie does only what's harmless: sign out and say who's signed in. Everything else that's a person's own, their
// devices and Connect phone, takes the node's address, or a phone's token, which no page can send.
//
// app is the app whose origin it is, nil on the node's.
func (s *Server) personal(node bool, app *workloads.AppManifest) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_patai/api/health", s.health)
	mux.HandleFunc("POST /_patai/api/sign-out", s.need(store.RoleMember, s.signOutHere))
	mux.HandleFunc("GET /_patai/api/me", s.need(store.RoleMember, s.me))
	mux.HandleFunc("GET /_patai/api/node", s.need(store.RoleMember, s.nodeForPhone))
	own := func(next authed) http.HandlerFunc { return s.need(store.RoleMember, s.ownOnly(node, next)) }
	mux.HandleFunc("PUT /_patai/api/me", own(s.renameSelf))
	mux.HandleFunc("GET /_patai/api/devices", own(s.ownDevices))
	mux.HandleFunc("DELETE /_patai/api/devices", own(s.signOutEverywhere))
	mux.HandleFunc("DELETE /_patai/api/devices/{id}", own(s.signOutOwnDevice))
	mux.HandleFunc("POST /_patai/api/connect", own(s.connectPhone))
	mux.HandleFunc("GET /_patai/api/activity", own(s.ownActivity))
	mux.HandleFunc("GET /_patai/api/usage", own(s.ownUsage))
	// Two-step sign-in (twostep.go): a person's authenticator, recovery codes and passkeys.
	mux.HandleFunc("GET /_patai/api/two-step", own(s.twoStepOf))
	mux.HandleFunc("POST /_patai/api/two-step/authenticator", own(s.startAuthenticator))
	mux.HandleFunc("POST /_patai/api/two-step/authenticator/confirm", own(s.confirmAuthenticator))
	mux.HandleFunc("DELETE /_patai/api/two-step/authenticator", own(s.stopAuthenticator))
	mux.HandleFunc("POST /_patai/api/two-step/recovery-codes", own(s.newOwnRecoveryCodes))
	mux.HandleFunc("POST /_patai/api/passkeys/options", own(s.newPasskeyOptions))
	mux.HandleFunc("POST /_patai/api/passkeys", own(s.addPasskey))
	mux.HandleFunc("DELETE /_patai/api/passkeys/{id}", own(s.removePasskey))
	if node {
		mux.HandleFunc("GET /_patai/sign-in", s.signInPage)
		mux.HandleFunc("GET /_patai/sign-in/", s.signInPage)
		mux.HandleFunc("GET /_patai/_next/", s.uiAsset)
		mux.HandleFunc("GET /_patai/apps/{app}/icon.svg", s.appIcon)
		mux.HandleFunc("GET /_patai/api/continue", s.continueTo)
		mux.HandleFunc("POST /_patai/api/sign-in", s.openLogin(s.signInHere))
		mux.HandleFunc("POST /_patai/api/sign-in/code", s.openLogin(s.signInCode))
		mux.HandleFunc("POST /_patai/api/passkey/options", s.openLogin(s.passkeyOptions))
		mux.HandleFunc("POST /_patai/api/passkey", s.openLogin(s.signInPasskey))
		mux.HandleFunc("POST /_patai/api/pair", s.openLogin(s.pair))
		// A new password takes the current one, unless a set-up code signed a phone in, which only a phone's token does.
		// A recovery code sets a new password, with the authenticator's code where it's on.
		mux.HandleFunc("POST /_patai/api/password", s.need(store.RoleMember, s.ownPassword))
		mux.HandleFunc("POST /_patai/api/recover", s.open(s.recover))
	} else {
		mux.HandleFunc("GET /_patai/sign-in", s.toNodeSignIn(*app))
		mux.HandleFunc("GET /_patai/sign-in/", s.toNodeSignIn(*app))
	}
	mux.HandleFunc("/_patai/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "not-found", "no such route")
	})
	return mux
}

// hostOf is the name a request came to, without its port: an IPv6 address in brackets, as it goes in an address.
func hostOf(r *http.Request) string {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return host
}

// nodeSignIn is the node's sign-in page at the name a request to an app came to, coming back to path there afterwards:
// "to continue to Chat" (patai_docs notes/app-sign-in.md, 6). switch and recover are the page's own.
func nodeSignIn(r *http.Request, app workloads.AppManifest, path string, extra url.Values) string {
	query := url.Values{"app": {app.Name}, "next": {"https://" + r.Host + path}}
	for key, values := range extra {
		query[key] = values
	}
	return "https://" + hostOf(r) + "/_patai/sign-in/?" + query.Encode()
}

// toNodeSignIn is /_patai/sign-in on an app's origin, as an app's pages link to it: the node's page, at its own address.
func (s *Server) toNodeSignIn(app workloads.AppManifest) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		next := query.Get("next")
		if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") ||
			strings.HasPrefix(next, "/_patai/") {
			next = "/"
		}
		extra := url.Values{}
		for _, key := range []string{"switch", "recover"} {
			if query.Get(key) == "1" {
				extra.Set(key, "1")
			}
		}
		http.Redirect(w, r, nodeSignIn(r, app, next, extra), http.StatusSeeOther)
	}
}

// continueTo is what the sign-in page says and where it goes afterwards: the app that sent the browser, by its
// manifest's title, and next, if it's a path at the node's address, an upstream app's sign-in there (oidc.go), or an
// address of an app's pages at the same name. Anything else goes to the grid, so the page never sends anyone to another
// site.
func (s *Server) continueTo(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	out := map[string]any{"app": nil, "next": "/"}
	raw := query.Get("next")
	if strings.HasPrefix(raw, oidcLogin+"?") {
		out["next"] = raw
		if client, ok := s.oidcClient(r.Context(), query.Get("app")); ok && client.Title != "" {
			out["app"] = client.Title
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") && !strings.HasPrefix(raw, "/\\") &&
		!strings.HasPrefix(raw, "/_patai/") {
		out["next"] = raw
		writeJSON(w, http.StatusOK, out)
		return
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || !strings.EqualFold(u.Hostname(), strings.Trim(hostOf(r), "[]")) {
		writeJSON(w, http.StatusOK, out)
		return
	}
	for _, app := range workloads.ReadApps(s.AppsPath) {
		if app.UI == nil || app.UI.Port == 0 || u.Port() != strconv.Itoa(app.UI.Port) {
			continue
		}
		out["next"] = u.String()
		if query.Get("app") == app.Name && app.Title != "" {
			out["app"] = app.Title
		}
		break
	}
	writeJSON(w, http.StatusOK, out)
}

// appIcon is an app's picture on the grid, from its folder in the signed release (workloads.AppManifest.Icon). The grid
// shows it as an image, where an SVG's script never runs, and the policy here refuses one anyway, opened on its own.
func (s *Server) appIcon(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("app")
	if !workloads.ValidName(name) {
		http.NotFound(w, r)
		return
	}
	app, err := workloads.ReadApp(s.AppsPath, name)
	if err != nil || app.Icon == "" {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(filepath.Join(s.AppsPath, app.Name, filepath.Base(app.Icon)))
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

// ownOnly lets a cookie through at the node's address only; a phone's token anywhere.
func (s *Server) ownOnly(node bool, next authed) authed {
	return func(w http.ResponseWriter, r *http.Request, p *Principal) {
		if !node && r.Header.Get("Authorization") == "" {
			fail(w, http.StatusForbidden, "account", "open your account at the node's address")
			return
		}
		next(w, r, p)
	}
}

// signInPage is the node's one sign-in page, the console UI's, at its own address.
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

// uiAsset is the console UI's files under /_patai/_next/, its asset prefix, which keeps them clear of anything an app
// serves at the same name.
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

// signInHere is a password's sign-in, at the node's address: the page's, or a phone's.
func (s *Server) signInHere(w http.ResponseWriter, r *http.Request) {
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
	// Someone with an authenticator gets a ticket for its code, not a session yet (twostep.go).
	if s.askSecondStep(w, p, kind) {
		return
	}
	token, err := s.startSession(w, r, p, kind, "password", false)
	if err != nil {
		s.failStore(w, err)
		return
	}
	if kind == kindBrowser {
		token = ""
	}
	s.signedIn(w, p, token, false)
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
	token, err := s.startSession(w, r, p, kindPhone, how, cd.setup)
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.signedIn(w, p, token, cd.setup)
}

func (s *Server) signOutHere(w http.ResponseWriter, r *http.Request, p *Principal) {
	s.signOut(w, r, p)
	w.WriteHeader(http.StatusNoContent)
}

// me is the person signed in, as their Account, the grid and the phone app show them. apps are those a person can have,
// each with where its pages are and whether they're there now: a phone finds Chat's port here.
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
	apps := s.appsWithPeople()
	if v, err := s.view(r.Context()); err == nil {
		for i, app := range apps {
			if port, err := strconv.Atoi(app.Port); err == nil {
				apps[i].On = v.ui[port]
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"person": person, "must_change_password": person.MustChange,
		"two_step_setup": p.TwoStepSetup, "device": p.Device, "session": p.SessionID, "apps": apps})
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
