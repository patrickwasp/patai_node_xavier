package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/http/httputil"
	"slices"
	"strings"
	"sync"
	"time"

	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// AppsHandler is the gateway for apps (docs/apps.md, The gateway): how an app with a key of its own reaches its APIs.
// It answers plain HTTP on 18000, which the firewall lets only containers reach, and takes nothing but an app's key, as
// a bearer token: owners' keys and people use the gateway on 443. An app reaches its own APIs that are on, each logged
// under the app's name as a key's requests are, with no limits but what admission gives its services.
func (s *Server) AppsHandler() http.Handler {
	s.persons.reaper.Do(func() { go s.reapPeople() })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Mode != ModeNormal {
			apiError(w, http.StatusServiceUnavailable, "server_error", "recovery", "this node needs service")
			return
		}
		v, err := s.view(r.Context())
		if err != nil {
			apiError(w, http.StatusServiceUnavailable, "server_error", "unavailable", "the node's root helper isn't answering")
			return
		}
		app, ok := v.keys[keyHash(r)]
		if !ok {
			// A WebSocket to a person's own container signs in with its first message (people.go).
			if isWebSocket(r) {
				for _, routes := range v.people {
					if _, _, ok := find(routes, r.URL.Path); ok {
						s.personSocket(w, r, v)
						return
					}
				}
			}
			apiError(w, http.StatusUnauthorized, "invalid_request_error", "invalid_api_key", "send the app's key")
			return
		}
		if s.peopleGateway(w, r, app) {
			return
		}
		if r.URL.Path == "/node" && r.Method == http.MethodGet {
			if !v.node[app] {
				apiError(w, http.StatusForbidden, "invalid_request_error", "node_not_declared", "this app's manifest doesn't ask for /node")
				return
			}
			s.nodeInfo(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/computers/") && len(v.people[app]) > 0 {
			s.computers(w, r, app, v)
			return
		}
		if service, prefix, ok := find(v.people[app], r.URL.Path); ok {
			s.personHTTP(w, r, app, service, prefix)
			return
		}
		routes := v.own[app]
		// Only what it chats with: its embeddings and image models aren't for a person to pick.
		if r.URL.Path == "/v1/models" || strings.HasPrefix(r.URL.Path, "/v1/models/") {
			chat := map[string]route{}
			if rt, ok := routes["/v1/chat/completions"]; ok {
				chat["/v1/chat/completions"] = rt
			}
			s.listModels(w, r, &view{routes: chat, models: v.models}, &store.Limits{}, s.outsideModels(app))
			return
		}
		if r.URL.Path == askPath {
			rt, ok := routes[askPath]
			if !ok {
				apiError(w, http.StatusNotFound, "invalid_request_error", "unknown_url", "this app's Models API is off")
				return
			}
			s.appModel(w, r, app, v.titles[app], rt.service)
			return
		}
		if r.URL.Path == voicesPath {
			s.listVoices(w, v, routes)
			return
		}
		// The person the app names for the call, if they have it: the app's word, which can only move its own use
		// between its own people (patai_docs notes/usage.md, 3).
		key := s.forPerson(r, appRef(app, v.titles[app]))
		if s.toOutside(w, r, app, key, &store.Limits{}) {
			return
		}
		rt, endpoint, ok := find(routes, r.URL.Path)
		if !ok {
			apiError(w, http.StatusNotFound, "invalid_request_error", "unknown_url", "this app has no API that's on at that path")
			return
		}
		s.forward(w, r, v, rt, endpoint, key, &store.Limits{})
	})
}

// keyHash is the SHA-256 of the bearer token a request has, in hex.
func keyHash(r *http.Request) string {
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || key == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// AppUI is an app's own web pages, on a port of their own (docs/apps.md, Isolation), from the service its manifest
// names, and the paths it routes to others from those: there while the app is on, with streams and WebSockets passed
// through. /_patai/ there is the node's: a person's own API, and a way to its sign-in page (personal.go). For an app
// whose people sign in to the node, the proxy is where a person is known (patai_docs notes/people.md, 2): it signs them
// in, sending a signed-out page to the node's sign-in page at the node's own address, refuses one without the app, and
// sends each request on with their assertion, so the app keeps no passwords or sessions. The node's cookie never reaches
// an app, nor does a phone's token, an app gets only the cookies it sets, and it can set only those (appResponse).
func (s *Server) AppUI(app workloads.AppManifest) http.Handler {
	personal := s.personal(false, &app)
	port := app.UI.Port
	proxies := map[string]*httputil.ReverseProxy{}
	for _, name := range append([]string{app.UI.Service}, slices.Collect(maps.Values(app.UI.Routes))...) {
		target, _ := serviceAddress(s.RecipesPath, name)
		if target == nil {
			continue
		}
		proxies[name] = &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(target)
				pr.Out.Host = pr.In.Host
				pr.SetXForwarded()
			},
			FlushInterval: -1,
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				fail(w, http.StatusBadGateway, "service-down", "it isn't answering")
			},
			ModifyResponse: func(resp *http.Response) error {
				appResponse(resp, app)
				return nil
			},
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.hostAllowed(r.Host) {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		// As on 443: a name's HSTS is the same on every port.
		h.Set("Strict-Transport-Security", "max-age=0")
		if strings.HasPrefix(r.URL.Path, "/_patai/") {
			personal.ServeHTTP(w, r)
			return
		}
		if !s.usable(w) {
			return
		}
		v, err := s.view(r.Context())
		proxy := proxies[app.UI.ServiceFor(r.URL.Path)]
		if err != nil || !v.ui[port] || proxy == nil {
			fail(w, http.StatusNotFound, "app-off", "its app is off")
			return
		}
		r.Header.Del(assertionHeader)
		if app.People != nil && app.People.SignIn == workloads.SignInNode && !app.People.IsOpen(r.URL.Path) {
			release, ok := s.gate(w, r, app)
			if !ok {
				return
			}
			defer release()
		}
		appCookies(r, app)
		proxy.ServeHTTP(w, r)
	})
}

// appResponse holds what an app's answer can do to the browser to the app (patai_docs notes/app-sign-in.md, 6, Cookies
// between apps). A browser keeps a cookie for every port of a name, so an app setting the node's cookie would sign the
// person in as someone else at every app, or out: only the cookies its manifest names get through. Clear-Site-Data
// clears every port's cookies too, so an app can't send it: signing out is the node's.
func appResponse(resp *http.Response, app workloads.AppManifest) {
	h := resp.Header
	if h.Get("X-Frame-Options") == "" {
		h.Set("X-Frame-Options", "SAMEORIGIN")
	}
	h.Del("Clear-Site-Data")
	set := h.Values("Set-Cookie")
	if len(set) == 0 {
		return
	}
	h.Del("Set-Cookie")
	for _, line := range set {
		c, err := http.ParseSetCookie(line)
		if err != nil || c.Name == sessionCookie || !slices.Contains(app.UI.Cookies, c.Name) {
			continue
		}
		h.Add("Set-Cookie", line)
	}
}

// appCookies takes the node's cookie off a request to an app, and for an app with people every cookie it doesn't set:
// a browser sends an app the cookies of every port of its name.
func appCookies(r *http.Request, app workloads.AppManifest) {
	cookies := r.Cookies()
	r.Header.Del("Cookie")
	for _, c := range cookies {
		if c.Name == sessionCookie {
			continue
		}
		if app.People != nil && !slices.Contains(app.UI.Cookies, c.Name) {
			continue
		}
		r.AddCookie(c)
	}
}

// gate signs a person in to an app's pages and API, or answers for it: signed out, the sign-in page for a page and 401
// for anything else; without the app, a page saying so and 403. A request that changes something with the node's cookie
// has to come from the app's own origin. It gives a release for what's held open on the session.
func (s *Server) gate(w http.ResponseWriter, r *http.Request, app workloads.AppManifest) (func(), bool) {
	byToken := strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")
	p := s.principal(r)
	if p == nil || p.Kind != "session" {
		if p == nil {
			s.unknownToken(r, app.Name)
		}
		signedOut(w, r, app)
		return nil, false
	}
	if p.MustChange {
		if wantsPage(r) {
			http.Redirect(w, r, nodeSignIn(r, app, r.URL.RequestURI(), nil), http.StatusSeeOther)
			return nil, false
		}
		fail(w, http.StatusForbidden, "choose-password", "choose a password first")
		return nil, false
	}
	// Owners require two-step sign-in of them, and they haven't set it up: the node's page first.
	if p.TwoStepSetup {
		if wantsPage(r) {
			http.Redirect(w, r, nodeSignIn(r, app, r.URL.RequestURI(), nil), http.StatusSeeOther)
			return nil, false
		}
		fail(w, http.StatusForbidden, "set-up-two-step", "set up two-step sign-in first")
		return nil, false
	}
	if !p.hasApp(app.Name) {
		s.refused(r, p, app.Name, "no app")
		title := app.Title
		if title == "" {
			title = app.Name
		}
		if wantsPage(r) {
			setPageHeaders(w)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprintf(w, noAppPage, html.EscapeString(title), html.EscapeString(title))
			return nil, false
		}
		fail(w, http.StatusForbidden, "no-app", "You don't have "+title+".")
		return nil, false
	}
	// A WebSocket is a GET a browser opens from any page, with the cookie, so it's held to the same rule as a change.
	if !byToken && (r.Method != http.MethodGet && r.Method != http.MethodHead || isWebSocket(r)) && !sameOrigin(r) {
		s.refused(r, p, app.Name, "another origin")
		fail(w, http.StatusForbidden, "origin", "this request came from another site")
		return nil, false
	}
	assertion, err := s.assertionFor(p, app.Name)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "node", "the node can't sign you in now")
		return nil, false
	}
	if byToken {
		r.Header.Del("Authorization")
	}
	r.Header.Set(assertionHeader, assertion)
	s.signins.touch(p.Session, app.Name)
	ctx, release := s.signins.hold(r.Context(), p.Session, app.Name)
	*r = *r.WithContext(ctx)
	return release, true
}

// wantsPage is a browser opening a page, rather than a page's script calling an API.
func wantsPage(r *http.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		(r.Header.Get("Sec-Fetch-Mode") == "navigate" || strings.Contains(r.Header.Get("Accept"), "text/html"))
}

// signedOut sends a page to the node's sign-in page, which comes back to it, and anything else a 401.
func signedOut(w http.ResponseWriter, r *http.Request, app workloads.AppManifest) {
	if wantsPage(r) {
		http.Redirect(w, r, nodeSignIn(r, app, r.URL.RequestURI(), nil), http.StatusSeeOther)
		return
	}
	fail(w, http.StatusUnauthorized, "signed-out", "sign in first")
}

const noAppPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title>
<style>body{font:16px/1.5 system-ui,sans-serif;margin:0;display:grid;place-items:center;min-height:100vh;background:#fafafa;color:#171717}
@media (prefers-color-scheme:dark){body{background:#0a0a0a;color:#ededed}a{color:#ededed}}main{text-align:center;padding:16px}a{color:#171717}</style></head>
<body><main><p>You don't have %s.</p><p><a href="/_patai/sign-in?switch=1">Sign in as someone else</a></p></main></body></html>`

// firstSegment is a path as far as its first part: the rest can hold a share link's key, an invite or a file's name,
// which owners and audit tokens would otherwise read in the trail for 90 days.
func firstSegment(path string) string {
	rest := strings.TrimPrefix(path, "/")
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		rest = rest[:i]
	}
	if len(rest) > 32 {
		rest = rest[:32]
	}
	return "/" + rest
}

// refusals keeps the trail from filling with the same refusal: one a session, app and reason an hour.
type refusals struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

// unknownToken writes a request with a bearer token the node doesn't know, or one that ran out, to the trail as a
// refusal: where it came from, what sent it and how, never the token or any part of it, and no person, since it names
// none. A phone left with an old token after a sign-out or a reset shows here (patai_docs notes/people.md, 10). One
// address's repeats are counted on one entry an hour. A browser's stale cookie isn't written: it's sent to the sign-in.
func (s *Server) unknownToken(r *http.Request, app string) {
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		return
	}
	a := s.accountEntry(r)
	a.Action, a.Target, a.App, a.Result = "refused", r.Method+" "+firstSegment(r.URL.Path), app, store.UnknownToken
	s.Store.AddAudit(a)
}

func (s *Server) refused(r *http.Request, p *Principal, app, why string) {
	key := p.Session + "\x00" + app + "\x00" + why
	s.refusals.mu.Lock()
	if s.refusals.seen == nil || len(s.refusals.seen) > 4096 {
		s.refusals.seen = map[string]time.Time{}
	}
	if at, ok := s.refusals.seen[key]; ok && time.Since(at) < time.Hour {
		s.refusals.mu.Unlock()
		return
	}
	s.refusals.seen[key] = time.Now()
	s.refusals.mu.Unlock()
	a := s.accountEntry(r)
	a.Actor, a.Person, a.Action, a.Target, a.Device, a.Session, a.App, a.Result = p.Actor(), p.UID, "refused",
		r.Method+" "+firstSegment(r.URL.Path), p.Device, store.ShortID(p.Session), app, why
	s.Store.AddAudit(a)
}
