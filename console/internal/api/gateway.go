package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"patai/console/internal/rootd"
	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// The gateway is the only way in to an app's APIs (docs/apps.md, The gateway): the services listen on
// loopback. It takes an API key, or the session of someone who can run apps. It
// sends each path to the service behind the API that has it, if that API and its app are on, keeps each key to its
// limits, and logs each request with what it used. Never what was asked or answered.

// view is the apps as the gateway sees them: the APIs that are on, by path, and each service's models.
type view struct {
	routes   map[string]route             // the APIs that are on, for owners' keys and people
	known    map[string]string            // every such API's path, on or not, to its title
	own      map[string]map[string]route  // the APIs that are on of each app with a key of its own, by app
	keys     map[string]string            // each app's key, as its SHA-256 in hex, to the app
	oidc     map[string]string            // each app's OpenID client secret, as its SHA-256 in hex, by app
	titles   map[string]string            // each app's title
	models   map[string][]string          // each service's models, the one it runs first
	settings map[string]map[string]any    // each service's settings, for the model it runs
	ui       map[int]bool                 // the ports of web UIs whose apps are on
	people   map[string]map[string]string // each app's APIs that are on whose service is run for each person: route to service
	running  map[string][]string          // each service run for each person: the people whose runs
	node     map[string]bool              // the apps whose manifest asks for GET /node
}

// number is one of a service's settings that's a number, or fallback without it.
func (v *view) number(service, name string, fallback float64) float64 {
	if value, ok := v.settings[service][name].(float64); ok {
		return value
	}
	return fallback
}

// choice is one of a service's settings that's a word, or fallback without it.
func (v *view) choice(service, name, fallback string) string {
	if value, ok := v.settings[service][name].(string); ok && value != "" {
		return value
	}
	return fallback
}

type route struct {
	app, api, service string
	target            *url.URL
	ready             *url.URL // its ready check, which answers 2xx once it can answer
	model             string   // the service its model is logged from: its own, or the app's chat for one with none
	unmetered         bool     // what it answers isn't a model's, such as search results, so it uses no tokens
}

// find is the route a path takes, and the route's own path: the path itself, or the longest route ending in / that it's
// under.
// stored is a route that takes or gives files rather than a model's answer.
func stored(path string) bool {
	for _, prefix := range []string{"/v1/audio/", "/v1/files", "/v1/containers"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func find[T any](routes map[string]T, path string) (T, string, bool) {
	if found, ok := routes[path]; ok {
		return found, path, true
	}
	var found T
	best := ""
	for prefix, candidate := range routes {
		if strings.HasSuffix(prefix, "/") && strings.HasPrefix(path, prefix) && len(prefix) > len(best) {
			found, best = candidate, prefix
		}
	}
	return found, best, best != ""
}

// How long what's chosen is taken as read. A change takes a job of seconds to minutes anyway.
const viewFor = 5 * time.Second

type views struct {
	mu   sync.Mutex
	at   time.Time
	last *view
}

// view reads what's chosen through patai-rootd, at most every few seconds.
func (s *Server) view(ctx context.Context) (*view, error) {
	s.views.mu.Lock()
	defer s.views.mu.Unlock()
	if s.views.last != nil && time.Since(s.views.at) < viewFor {
		return s.views.last, nil
	}
	ctx, cancel := context.WithTimeout(ctx, rootdWait)
	defer cancel()
	resp, err := s.Rootd.Call(ctx, rootd.Request{Verb: "apps-shown"})
	if err != nil {
		return nil, err
	}
	var shown workloads.Shown
	if err := json.Unmarshal([]byte(resp.Output), &shown); err != nil {
		return nil, err
	}
	v := &view{routes: map[string]route{}, known: map[string]string{}, own: map[string]map[string]route{},
		keys: map[string]string{}, titles: map[string]string{}, models: map[string][]string{},
		settings: map[string]map[string]any{}, ui: map[int]bool{}, people: map[string]map[string]string{},
		running: shown.People, node: map[string]bool{}, oidc: shown.OIDC}
	for _, app := range workloads.ReadApps(s.AppsPath) {
		on := slices.Contains(shown.Chosen, app.Name)
		v.titles[app.Name] = app.Title
		v.node[app.Name] = app.Node
		routes := v.routes
		if app.Key != "" {
			routes = map[string]route{}
			v.own[app.Name] = routes
			if hash, ok := shown.Keys[app.Name]; ok {
				v.keys[hash] = app.Name
			}
		}
		chat := ""
		for _, api := range app.APIs {
			if api.Always {
				chat = api.Service
			}
		}
		for _, api := range app.APIs {
			if app.Key == "" {
				for _, path := range api.Routes {
					v.known[path] = api.Title
				}
			}
			if !on || !api.Always && !slices.Contains(shown.APIs[app.Name], api.Name) {
				continue
			}
			// Only an app's own server, with its key, says whose a request is (people.go).
			if api.Person {
				if app.Key != "" {
					if v.people[app.Name] == nil {
						v.people[app.Name] = map[string]string{}
					}
					for _, path := range api.Routes {
						v.people[app.Name][path] = api.Service
					}
				}
				continue
			}
			target, ready := serviceAddress(s.RecipesPath, api.Service)
			if target == nil {
				continue
			}
			model, unmetered := api.Service, false
			if lib, ok := shown.Models[model]; !ok || len(lib.Have) == 0 && lib.Use == "" {
				// A service with no model: the agentic API answers with chat's, and an app's own search with none.
				model = chat
				if app.Key != "" {
					model, unmetered = "", true
				}
			}
			// In the manifest's order, so a later API that's on takes a route an earlier one has. Audio is no tokens: a
			// recording goes one way, and text or another recording comes back. Nor are files, which are stored, not read
			// by a model: an upload would otherwise count as tokens by its size.
			for _, path := range api.Routes {
				routes[path] = route{app: app.Name, api: api.Name, service: api.Service, target: target, ready: ready, model: model,
					unmetered: unmetered || stored(path)}
			}
		}
		if on && app.UI != nil {
			v.ui[app.UI.Port] = true
		}
	}
	for name, lib := range shown.Models {
		models := []string{}
		if lib.Use != "" {
			models = append(models, lib.Use)
		}
		for _, model := range lib.Have {
			if !slices.Contains(models, model) {
				models = append(models, model)
			}
		}
		v.models[name] = models
	}
	for name, settings := range shown.Settings {
		v.settings[name] = settings.Values
	}
	s.views.last, s.views.at = v, time.Now()
	return v, nil
}

// serviceAddress is where a service answers, from its ready check, which is on loopback, and the ready check itself.
func serviceAddress(recipes, name string) (*url.URL, *url.URL) {
	m, err := workloads.ReadManifest(recipes, name)
	if err != nil || !strings.HasPrefix(m.Ready, "http://127.0.0.1:") {
		return nil, nil
	}
	ready, err := url.Parse(m.Ready)
	if err != nil {
		return nil, nil
	}
	return &url.URL{Scheme: ready.Scheme, Host: ready.Host}, ready
}

// apiError answers in OpenAI's shape, which is what an API's clients read.
func apiError(w http.ResponseWriter, status int, kind, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"message": message, "type": kind, "param": nil, "code": code}})
}

// caller is who a request to an API is from, and what they may use. A key has limits, and a person has none.
func (s *Server) caller(w http.ResponseWriter, r *http.Request) (*Principal, *store.Limits, bool) {
	if !s.usable(w) {
		return nil, nil, false
	}
	p := s.principal(r)
	if p == nil {
		s.unknownToken(r, "api")
		apiError(w, http.StatusUnauthorized, "invalid_request_error", "invalid_api_key", "send an API key as a bearer token")
		return nil, nil, false
	}
	if !p.isKey() && !p.has("operator") {
		apiError(w, http.StatusForbidden, "invalid_request_error", "forbidden", "your role can't use the apps")
		return nil, nil, false
	}
	// Everything here can run a model, so a page on another site mustn't reach it through a session, and that
	// includes a WebSocket, which browsers open across origins.
	if p.Kind == "session" && r.Header.Get("Origin") != "" && !sameOrigin(r) {
		apiError(w, http.StatusForbidden, "invalid_request_error", "origin", "this request came from another site")
		return nil, nil, false
	}
	if p.Kind != "token" {
		return p, &store.Limits{}, true
	}
	limits, err := s.Store.KeyLimits(p.TokenID)
	if err != nil {
		log.Printf("store: %v", err)
		apiError(w, http.StatusServiceUnavailable, "server_error", "storage", "the node can't read this key's limits")
		return nil, nil, false
	}
	return p, &limits, true
}

// strip takes the caller's credentials off a request, so no service sees them.
func strip(r *http.Request) {
	r.Header.Del("Authorization")
	r.Header.Del(forHeader)
	r.Header.Del(partHeader)
	stripCookie(r, sessionCookie)
}

// apis serves /v1/.
func (s *Server) apis() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, limits, ok := s.caller(w, r)
		if !ok {
			return
		}
		v, err := s.view(r.Context())
		if err != nil {
			apiError(w, http.StatusServiceUnavailable, "server_error", "unavailable", "the node's root helper isn't answering")
			return
		}
		if r.URL.Path == "/v1/models" || strings.HasPrefix(r.URL.Path, "/v1/models/") {
			var outside []modelEntry
			if len(limits.APIs) == 0 || slices.Contains(limits.APIs, outsideAPI) {
				outside = s.outsideModels("ai-api")
			}
			s.listModels(w, r, v, limits, outside)
			return
		}
		if r.URL.Path == voicesPath {
			s.listVoices(w, v, v.routes)
			return
		}
		// Owners' keys reach models from services while the owner lets "ai-api" use them.
		key := keyOf(p, v.titles[apiApp])
		if s.toOutside(w, r, apiApp, key, limits) {
			return
		}
		rt, endpoint, ok := find(v.routes, r.URL.Path)
		if !ok {
			if title, _, known := find(v.known, r.URL.Path); known {
				apiError(w, http.StatusNotFound, "invalid_request_error", "api_off", title+" is off on this node")
			} else {
				apiError(w, http.StatusNotFound, "invalid_request_error", "unknown_url", "no API here has that path")
			}
			return
		}
		s.forward(w, r, v, rt, endpoint, key, limits)
	})
}

// forward sends a request on its route to the service behind it, held to the key's limits. From here on, a request is
// logged, refused or not, by its route: a stored response's id isn't for the log. The model is the one the service runs,
// not what the answer says: llama.cpp repeats the request's.
func (s *Server) forward(w http.ResponseWriter, r *http.Request, v *view, rt route, endpoint string, key keyRef, limits *store.Limits) {
	start := time.Now()
	rec := s.record(r, key, start)
	rec.API, rec.Endpoint, rec.Place = rt.api, endpoint, store.PlaceNode
	// Files and a code interpreter's containers are kept, not a model's work: they're in the log, not in the totals.
	if models := v.models[rt.model]; len(models) > 0 && rt.api != "images" && !kept(endpoint) {
		rec.Model = models[0]
	}
	sw := &statusWriter{ResponseWriter: w}
	// Deferred, as ReverseProxy ends a stream whose client has gone with a panic, which net/http expects.
	defer func() {
		if rec.Status == 0 {
			rec.Status = sw.status
		}
		if r.Context().Err() != nil && rec.Status < 400 {
			rec.Status = 499 // the client went before the end
		}
		if rec.Status == 0 {
			rec.Status = http.StatusOK
		}
		rec.Millis = time.Since(start).Milliseconds()
		// The model's own time, where it says: llama.cpp's reading and writing, without its wait for a slot.
		if rec.ModelMillis == 0 {
			rec.ModelMillis = rec.Millis
		}
		s.book.add(*rec)
	}()
	if len(limits.APIs) > 0 && !slices.Contains(limits.APIs, rt.api) {
		apiError(sw, http.StatusForbidden, "invalid_request_error", "api_not_allowed", "this key can't use "+rt.api)
		return
	}
	release, ok := s.admit(sw, r, key, limits, rt.api)
	if !ok {
		return
	}
	defer release()
	strip(r)
	r.Header.Set(callerHeader, key.caller)
	// Counted on its model until it's answered, so the night model changes only between answers (night.go).
	on := rt.model
	if on == "" {
		on = rt.service
	}
	last := s.working.add(on, strings.EqualFold(r.Header.Get(backgroundHeader), "background"))
	defer func() {
		if last() {
			s.wakePlans()
		}
	}()
	answered := s.slots.pin(r, v, rt, endpoint)
	defer answered()
	// A WebSocket's frames would pass the meter uncounted.
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		apiError(sw, http.StatusBadRequest, "invalid_request_error", "websocket", "use HTTP here, streamed if you like")
		return
	}
	if rt.api == "images" {
		s.images(sw, r, rt, v, rec)
		return
	}
	if rt.unmetered {
		s.proxy(rt.target).ServeHTTP(sw, r)
		return
	}
	sent := &counted{ReadCloser: r.Body}
	r.Body = sent
	defer func() {
		// A stream cut short has no usage: its tokens are counted from what was sent each way.
		if rec.InputTokens == 0 && rec.OutputTokens == 0 && (sent.n > 0 || rec.Chunks > 0) {
			rec.InputTokens, rec.OutputTokens = (sent.n+3)/4, rec.Chunks
		}
		// Embeddings write no tokens: an answer without usage would count its vectors as output.
		if rt.api == "embeddings" {
			rec.OutputTokens = 0
		}
	}()
	s.proxy(rt.target).ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), meteredKey{}, metered{rec, sent})))
}

// backgroundHeader marks a request nobody is waiting on, such as Chat's scheduled work, patbot's and its side calls
// (patai_chat docs/patbot.md, Thinking ahead): it goes to the model server's last slot, so the conversations people are
// in keep the others, and llama-server's cache of them.
const backgroundHeader = "X-Patai-Priority"

// slotted are llama-server's paths that read a prompt into one of its slots, which a request can name as `id_slot`.
var slotted = map[string]bool{"/v1/chat/completions": true, "/v1/completions": true, "/v1/responses": true}

// slots is where the gateway sends each request for a completion while its service answers two or more at once
// (docs/apps.md, Settings): one nobody is waiting on to llama-server's last slot, and every other to one of the rest, so
// a background call never takes a person's conversation, and llama-server's cache of it, from its slot. llama-server
// can't be told to keep a slot for some requests: one that names none takes the slot holding nearly all of its prompt,
// or else the one used least lately, which may be the last. So the gateway names one, from what it last sent each slot
// but the last, which it keeps in memory only.
type slots struct {
	mu    sync.Mutex
	kept  map[string][]*slotUse // by service
	clock uint64
}

// slotUse is what the gateway last sent a slot.
type slotUse struct {
	prompt []byte // its promptOf
	used   uint64 // when, by the clock
	busy   int    // requests there now
}

// pin names the slot a request for a completion goes to, as `id_slot`, and the function it returns is called once it's
// answered. One that names a slot already, or isn't JSON, goes as it is. The header never reaches the service.
func (sl *slots) pin(r *http.Request, v *view, rt route, endpoint string) func() {
	answered := func() {}
	background := strings.EqualFold(r.Header.Get(backgroundHeader), "background")
	r.Header.Del(backgroundHeader)
	parallel, _ := v.settings[rt.service]["parallel"].(float64)
	if r.Body == nil || !slotted[endpoint] || parallel < 2 {
		return answered
	}
	body, err := io.ReadAll(r.Body)
	r.Body.Close()
	set := func(b []byte) {
		r.Body = io.NopCloser(bytes.NewReader(b))
		r.ContentLength = int64(len(b))
		r.Header.Set("Content-Length", strconv.Itoa(len(b)))
	}
	var fields map[string]json.RawMessage
	if err != nil || json.Unmarshal(body, &fields) != nil || fields == nil || fields["id_slot"] != nil {
		set(body)
		return answered
	}
	slot := int(parallel) - 1
	if !background {
		slot, answered = sl.take(rt.service, slot, fields)
	}
	fields["id_slot"] = json.RawMessage(strconv.Itoa(slot))
	pinned, err := json.Marshal(fields)
	if err != nil {
		answered()
		set(body)
		return func() {}
	}
	set(pinned)
	return answered
}

// take is which of the first n slots a person's request goes to: the one whose last request it goes on from, or that
// holds at least 95% of it, as llama-server's own choice (workloads/llama-cpp/compose.yaml), or else the one used least
// lately of those with no request now, as llama-server would. With n 1 that's slot 0.
func (sl *slots) take(service string, n int, fields map[string]json.RawMessage) (int, func()) {
	if n == 1 {
		return 0, func() {}
	}
	prompt := promptOf(fields)
	sl.mu.Lock()
	defer sl.mu.Unlock()
	uses := sl.kept[service]
	if len(uses) != n {
		uses = make([]*slotUse, n)
		for i := range uses {
			uses[i] = &slotUse{}
		}
		if sl.kept == nil {
			sl.kept = map[string][]*slotUse{}
		}
		sl.kept[service] = uses
	}
	pick, shared := -1, 0
	for i, u := range uses {
		common := commonPrefix(u.prompt, prompt)
		if len(u.prompt) > 0 && common > shared && (common == len(u.prompt) || common*20 >= len(prompt)*19) {
			pick, shared = i, common
		}
	}
	if pick < 0 {
		pick = 0
		for i, u := range uses {
			if u.before(uses[pick]) {
				pick = i
			}
		}
	}
	u := uses[pick]
	sl.clock++
	u.prompt, u.used = prompt, sl.clock
	u.busy++
	return pick, func() {
		sl.mu.Lock()
		u.busy--
		sl.mu.Unlock()
	}
}

// before is whether a slot is better than another for a conversation none holds: with no request now, then empty, then
// used less lately.
func (u *slotUse) before(other *slotUse) bool {
	if (u.busy == 0) != (other.busy == 0) {
		return u.busy == 0
	}
	if (u.prompt == nil) != (other.prompt == nil) {
		return u.prompt == nil
	}
	return u.used < other.used
}

// promptOf is what a request asks the model to read, near enough, in the order a chat template reads it: its tools and
// instructions, then its messages or input items, one to a line, or its prompt. Two requests share about as much of it
// as of their prompts, and one that goes on from another starts with all of the other's.
func promptOf(fields map[string]json.RawMessage) []byte {
	var b bytes.Buffer
	for _, name := range []string{"tools", "instructions", "messages", "input", "prompt"} {
		raw, ok := fields[name]
		if !ok {
			continue
		}
		b.WriteByte(0)
		b.WriteString(name)
		b.WriteByte(0)
		var text string
		var items []json.RawMessage
		switch {
		case json.Unmarshal(raw, &text) == nil:
			b.WriteString(text)
		case json.Unmarshal(raw, &items) == nil:
			for _, item := range items {
				b.Write(item)
				b.WriteByte('\n')
			}
		default:
			b.Write(raw)
		}
	}
	return b.Bytes()
}

// commonPrefix is how many bytes a and b start with in common.
func commonPrefix(a, b []byte) int {
	n := min(len(a), len(b))
	for i := range n {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

// counted is a request body, and how much of it was read.
type counted struct {
	io.ReadCloser
	n int64
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.n += int64(n)
	return n, err
}

type keyRef struct {
	id   int64
	name string // what the log calls it: the key's name, the app's title, or the person's name
	// caller is who the service is told the request is from (callerHeader): a key by its id, a person by name, or an
	// app by its name.
	caller string
	// app is the app the request counts towards: the one whose key it came with, or the AI API's on 443.
	app, appTitle string
	// who is whose use it is in the totals (store.WhoPerson, WhoKey or WhoApp), and person the id the log keeps, for a
	// person's own calls on 443.
	who, whoName, person string
}

// callerHeader tells a service who a request is from, so what it keeps can be the caller's alone, as agentic-api keeps
// a code interpreter's containers. The gateway sets it on every request it sends on, over whatever a client sent.
const callerHeader = "X-Patai-Caller"

// apiApp is the app a request on 443 counts towards: a person or a key using the node's API directly.
const apiApp = "ai-api"

// keyOf is how a request on 443 is logged: a key by its id and name, and a person by name, with no id.
func keyOf(p *Principal, title string) keyRef {
	if title == "" {
		title = "AI API"
	}
	if p.Kind == "token" {
		name := strings.TrimPrefix(p.Name, "token:")
		return keyRef{id: p.TokenID, name: name, caller: fmt.Sprintf("key:%d", p.TokenID), app: apiApp, appTitle: title,
			who: fmt.Sprintf("%s%d", store.WhoKey, p.TokenID), whoName: name}
	}
	return keyRef{name: p.Display, caller: "person:" + p.Name, app: apiApp, appTitle: title,
		who: store.WhoPerson + p.UID, whoName: p.Display, person: p.UID}
}

// appRef is an app's own key, as the gateway for apps logs it: its use is the app's own until it names a person.
func appRef(app, title string) keyRef {
	return keyRef{name: title, caller: "app:" + app, app: app, appTitle: title, who: store.WhoApp, whoName: title}
}

// admit holds a key to its limits: requests at once, the size of one, and what it may use in a day. A request can
// take a key past a day's limit, as what it uses is only known once it's answered, and the next is refused.
func (s *Server) admit(w http.ResponseWriter, r *http.Request, key keyRef, limits *store.Limits, api string) (func(), bool) {
	if key.id == 0 {
		return func() {}, true
	}
	if limits.MaxBody > 0 {
		if r.ContentLength > limits.MaxBody {
			apiError(w, http.StatusRequestEntityTooLarge, "invalid_request_error", "request_too_large",
				"this key's requests can be "+strconv.FormatInt(limits.MaxBody, 10)+" bytes at most")
			return nil, false
		}
		r.Body = http.MaxBytesReader(w, r.Body, limits.MaxBody)
	}
	if limits.TokensPerDay > 0 || limits.ImagesPerDay > 0 {
		tokens, images, err := s.book.used(s.Store, key.id, store.Day(time.Now(), s.loc()))
		if err != nil {
			log.Printf("store: %v", err)
			apiError(w, http.StatusServiceUnavailable, "server_error", "storage", "the node can't read this key's usage")
			return nil, false
		}
		if limits.TokensPerDay > 0 && api != "images" && tokens >= limits.TokensPerDay ||
			limits.ImagesPerDay > 0 && api == "images" && images >= limits.ImagesPerDay {
			w.Header().Set("Retry-After", strconv.Itoa(untilTomorrow(s.loc())))
			apiError(w, http.StatusTooManyRequests, "rate_limit_error", "daily_limit", "this key has used its day's limit")
			return nil, false
		}
	}
	s.inflight.Lock()
	defer s.inflight.Unlock()
	if s.inflight.count == nil {
		s.inflight.count = map[int64]int64{}
	}
	if limits.MaxConcurrent > 0 && s.inflight.count[key.id] >= limits.MaxConcurrent {
		apiError(w, http.StatusTooManyRequests, "rate_limit_error", "too_many_at_once",
			"this key can make "+strconv.FormatInt(limits.MaxConcurrent, 10)+" requests at once")
		return nil, false
	}
	s.inflight.count[key.id]++
	return func() {
		s.inflight.Lock()
		defer s.inflight.Unlock()
		if s.inflight.count[key.id]--; s.inflight.count[key.id] <= 0 {
			delete(s.inflight.count, key.id)
		}
	}, true
}

// untilTomorrow is the seconds until the node's next midnight, when a key's day's limits start again.
func untilTomorrow(zone *time.Location) int {
	now := time.Now().In(zone)
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, zone)
	return int(midnight.Sub(now).Seconds()) + 1
}

type inflight struct {
	sync.Mutex
	count map[int64]int64
}

// listModels is /v1/models: each model an API that's on runs, and the images API's checkpoints. A model's architecture
// is what its service says, as llama.cpp does: what it takes in, so an app knows whether the chat model sees photos.
// `ready` is whether its service answers its ready check now: false while it starts, as llama.cpp reading its model
// after a boot or a change of model or settings, so an app can say it's getting ready.
// listModels is the models the unit runs for the APIs the caller may use, and `outside`, those of services it may.
func (s *Server) listModels(w http.ResponseWriter, r *http.Request, v *view, limits *store.Limits, outside []modelEntry) {
	type model = modelEntry
	list := []model{}
	seen := map[string]bool{}
	for _, path := range sortedKeys(v.routes) {
		rt := v.routes[path]
		if seen[rt.service] || len(limits.APIs) > 0 && !slices.Contains(limits.APIs, rt.api) {
			continue
		}
		seen[rt.service] = true
		// Each service runs one model, its first: the rest are kept, or are its parts.
		names := v.models[rt.service]
		if len(names) > 1 {
			names = names[:1]
		}
		ready := answers(r.Context(), rt.ready)
		var night *nightView
		var ask *askView
		if p, ok := s.plan(rt.service); ok {
			night = p.nightView(time.Now(), inUse(v, rt.service))
			// What for is the app's words, which can say what a person asked it: for owners, on the Models page.
			if ask = p.askView(time.Now(), inUse(v, rt.service)); ask != nil {
				ask.For = ""
			}
		}
		for _, name := range names {
			list = append(list, model{ID: name, Object: "model", OwnedBy: s.Hostname,
				Architecture: architecture(r.Context(), rt.target, name), Ready: &ready, Night: night, Ask: ask})
		}
	}
	list = append(list, outside...)
	if id := strings.TrimPrefix(r.URL.Path, "/v1/models/"); id != r.URL.Path {
		for _, m := range list {
			if m.ID == id {
				writeJSON(w, http.StatusOK, m)
				return
			}
		}
		apiError(w, http.StatusNotFound, "invalid_request_error", "model_not_found", "no model here is called that")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": list})
}

// answers is whether a service's ready check answers 2xx now. llama.cpp answers 503 to everything while it reads its
// model, and a container that isn't running doesn't answer at all.
func answers(ctx context.Context, ready *url.URL) bool {
	if ready == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ready.String(), nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

// architecture is the model's own /v1/models entry's, which llama.cpp gives as {"input_modalities": ["text", "image"],
// "output_modalities": ["text"]}, or nil from a service that doesn't say, or isn't answering yet.
func architecture(ctx context.Context, service *url.URL, name string) json.RawMessage {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, service.JoinPath("/v1/models").String(), nil)
	if err != nil {
		return nil
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var list struct {
		Data []struct {
			ID           string          `json:"id"`
			Architecture json.RawMessage `json:"architecture"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&list) != nil {
		return nil
	}
	for _, m := range list.Data {
		if m.ID == name && json.Valid(m.Architecture) && bytes.HasPrefix(bytes.TrimSpace(m.Architecture), []byte("{")) {
			return m.Architecture
		}
	}
	return nil
}

// voicesPath lists the text-to-speech voices, which OpenAI's API has no path for.
const voicesPath = "/v1/audio/voices"

// listVoices is the voices of the speech API that's on whose models the unit keeps, in the recipe's order, each with
// its locale and engine: one for each language in each engine.
func (s *Server) listVoices(w http.ResponseWriter, v *view, routes map[string]route) {
	rt, ok := routes["/v1/audio/speech"]
	if !ok {
		apiError(w, http.StatusNotFound, "invalid_request_error", "api_off", "text to speech is off on this node")
		return
	}
	type voice struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Locale string `json:"locale"`
		Engine string `json:"engine"`
	}
	list := []voice{}
	if m, err := workloads.ReadManifest(s.RecipesPath, rt.service); err == nil {
		for _, found := range m.Voices {
			if slices.Contains(v.models[rt.service], found.Model) {
				list = append(list, voice{ID: found.ID, Name: found.Title, Locale: found.Locale, Engine: found.Engine})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"voices": list})
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

type meteredKey struct{}

// metered is what the meter needs of a request: its line in the log, and how much it sent.
type metered struct {
	rec  *store.APIRequest
	sent *counted
}

// proxy passes a request to a service as it is, streamed, and meters the answer on its way back.
func (s *Server) proxy(target *url.URL) *httputil.ReverseProxy {
	s.proxies.Lock()
	defer s.proxies.Unlock()
	if s.proxies.byHost == nil {
		s.proxies.byHost = map[string]*httputil.ReverseProxy{}
	}
	if proxy, ok := s.proxies.byHost[target.Host]; ok {
		return proxy
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.FlushInterval = -1
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		if r.Context().Err() != nil {
			// The client went: nobody reads this, and the log says so.
			w.WriteHeader(499)
			return
		}
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			apiError(w, http.StatusRequestEntityTooLarge, "invalid_request_error", "request_too_large", "that request is too big for this key")
			return
		}
		apiError(w, http.StatusBadGateway, "server_error", "service_down", "the service behind this API isn't answering")
	}
	proxy.ModifyResponse = func(resp *http.Response) error {
		if m, ok := resp.Request.Context().Value(meteredKey{}).(metered); ok {
			resp.Body = newMeter(resp.Body, m.rec, m.sent, strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream"))
		}
		return nil
	}
	s.proxies.byHost[target.Host] = proxy
	return proxy
}

type proxies struct {
	sync.Mutex
	byHost map[string]*httputil.ReverseProxy
}

// meter reads what an answer used, as it passes. It reads usage only where an answer puts it: at the top of the JSON, or
// of a stream's event, in a Responses event's response, or in Anthropic's message_start's message. So nothing a request
// has the answer repeat, such as its tools or metadata, can stand in for it. A JSON answer is read as it passes, keeping
// none of it, so one of any size is counted. A stream's counts are taken field by field: Anthropic's give the input at
// the start and the output at the end. llama.cpp's timings stand in where there's no usage. An answer with neither is
// counted from its size, a token for each 4 bytes each way, and a stream's from its events, a token each, as is an event
// too big to keep.
type meter struct {
	body    io.ReadCloser
	rec     *store.APIRequest
	sent    *counted // the request's body, for an answer that says nothing
	stream  bool
	buf     []byte   // the stream's line so far
	over    bool     // it outgrew meterKeep
	size    int64    // the answer's bytes
	used    counts   // from usage
	timed   counts   // from timings
	cost    *float64 // what the service says it charged, in US dollars, as OpenRouter does
	worked  *float64 // llama.cpp's milliseconds reading and writing
	done    bool
	pipe    *io.PipeWriter // to scan, which reads a JSON answer
	scanned chan struct{}
}

func newMeter(body io.ReadCloser, rec *store.APIRequest, sent *counted, stream bool) *meter {
	m := &meter{body: body, rec: rec, sent: sent, stream: stream}
	if !stream {
		reader, writer := io.Pipe()
		m.pipe, m.scanned = writer, make(chan struct{})
		go m.scan(reader)
	}
	return m
}

// scan reads a JSON answer as it passes, for its top-level usage and timings, skipping the rest token by token.
func (m *meter) scan(r io.Reader) {
	defer close(m.scanned)
	// Whatever's left, so the answer never waits on this.
	defer io.Copy(io.Discard, r)
	dec := json.NewDecoder(r)
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return
	}
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return
		}
		if key == "usage" || key == "timings" {
			var raw json.RawMessage
			if dec.Decode(&raw) != nil {
				return
			}
			m.take(append(append([]byte(`{"`+key+`":`), raw...), '}'))
		} else if skip(dec) != nil {
			return
		}
	}
}

// skip passes over one JSON value.
func skip(dec *json.Decoder) error {
	depth := 0
	for {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
		if depth == 0 {
			return nil
		}
	}
}

type counts struct{ prompt, cached, completion *int64 }

const meterKeep = 16 << 20

func (m *meter) Read(p []byte) (int, error) {
	n, err := m.body.Read(p)
	if n > 0 {
		m.size += int64(n)
		if m.stream {
			m.lines(p[:n])
		} else {
			m.pipe.Write(p[:n])
		}
	}
	return n, err
}

func (m *meter) keep(p []byte) {
	if m.over {
		return
	}
	if len(m.buf)+len(p) > meterKeep {
		m.over, m.buf = true, nil
		return
	}
	m.buf = append(m.buf, p...)
}

func (m *meter) lines(p []byte) {
	for len(p) > 0 {
		line, rest, found := bytes.Cut(p, []byte("\n"))
		m.keep(line)
		if !found {
			return
		}
		m.event()
		m.buf, m.over = m.buf[:0], false
		p = rest
	}
}

func (m *meter) event() {
	data, ok := bytes.CutPrefix(bytes.TrimSpace(m.buf), []byte("data:"))
	if !ok && !m.over {
		return
	}
	if data = bytes.TrimSpace(data); bytes.Equal(data, []byte("[DONE]")) {
		return
	}
	m.rec.Chunks++
	if !m.over {
		m.take(data)
	}
}

// usage is an answer's, in OpenAI's shapes or Anthropic's, whose input leaves out what it read from its cache. What
// came from a cache is in OpenAI's details, or Anthropic's cache reads. OpenRouter adds what it charged, in dollars.
type usage struct {
	PromptTokens     *int64   `json:"prompt_tokens"`
	CompletionTokens *int64   `json:"completion_tokens"`
	InputTokens      *int64   `json:"input_tokens"`
	OutputTokens     *int64   `json:"output_tokens"`
	CacheRead        *int64   `json:"cache_read_input_tokens"`
	CacheCreation    *int64   `json:"cache_creation_input_tokens"`
	PromptDetails    *cached  `json:"prompt_tokens_details"`
	InputDetails     *cached  `json:"input_tokens_details"`
	Cost             *float64 `json:"cost"`
}

type cached struct {
	CachedTokens *int64 `json:"cached_tokens"`
}

// llama.cpp's: the prompt tokens it read, less those it had cached, and how long it took to read and write.
type timings struct {
	CacheN      *int64   `json:"cache_n"`
	PromptN     *int64   `json:"prompt_n"`
	PredictedN  *int64   `json:"predicted_n"`
	PromptMS    *float64 `json:"prompt_ms"`
	PredictedMS *float64 `json:"predicted_ms"`
}

// answer is where usage can be in an answer or an event.
type answer struct {
	Usage    *usage   `json:"usage"`
	Timings  *timings `json:"timings"`
	Response *struct {
		Usage *usage `json:"usage"`
	} `json:"response"`
	Message *struct {
		Usage *usage `json:"usage"`
	} `json:"message"`
}

func (m *meter) take(data []byte) {
	var a answer
	if json.Unmarshal(data, &a) != nil {
		return
	}
	for _, u := range []*usage{a.Usage, responseUsage(a), messageUsage(a)} {
		if u == nil {
			continue
		}
		if u.PromptTokens != nil {
			m.used.prompt = nonNegative(*u.PromptTokens)
		} else if u.InputTokens != nil {
			m.used.prompt = nonNegative(*u.InputTokens + value(u.CacheRead) + value(u.CacheCreation))
		}
		if u.CompletionTokens != nil {
			m.used.completion = nonNegative(*u.CompletionTokens)
		} else if u.OutputTokens != nil {
			m.used.completion = nonNegative(*u.OutputTokens)
		}
		switch {
		case u.PromptDetails != nil && u.PromptDetails.CachedTokens != nil:
			m.used.cached = nonNegative(*u.PromptDetails.CachedTokens)
		case u.InputDetails != nil && u.InputDetails.CachedTokens != nil:
			m.used.cached = nonNegative(*u.InputDetails.CachedTokens)
		case u.CacheRead != nil:
			m.used.cached = nonNegative(*u.CacheRead)
		}
		if u.Cost != nil && *u.Cost >= 0 && *u.Cost < 1e6 {
			m.cost = u.Cost
		}
	}
	if t := a.Timings; t != nil {
		if t.CacheN != nil || t.PromptN != nil {
			m.timed.prompt = nonNegative(value(t.CacheN) + value(t.PromptN))
		}
		if t.CacheN != nil {
			m.timed.cached = nonNegative(*t.CacheN)
		}
		if t.PredictedN != nil {
			m.timed.completion = nonNegative(*t.PredictedN)
		}
		if t.PromptMS != nil || t.PredictedMS != nil {
			ms := max(fvalue(t.PromptMS), 0) + max(fvalue(t.PredictedMS), 0)
			m.worked = &ms
		}
	}
}

func fvalue(n *float64) float64 {
	if n == nil {
		return 0
	}
	return *n
}

func responseUsage(a answer) *usage {
	if a.Response == nil {
		return nil
	}
	return a.Response.Usage
}

func messageUsage(a answer) *usage {
	if a.Message == nil {
		return nil
	}
	return a.Message.Usage
}

func value(n *int64) int64 {
	if n == nil {
		return 0
	}
	return *n
}

func nonNegative(n int64) *int64 {
	n = max(n, 0)
	return &n
}

// finish puts the counts in the log: usage's, timings' without it, or the sizes without either. What came from a
// cache is usage's or llama.cpp's, and never more than the input. The model's time and the service's charge go in
// where the answer gave them.
func (m *meter) finish() {
	switch {
	case m.used.prompt != nil || m.used.completion != nil:
		m.rec.InputTokens, m.rec.OutputTokens = value(m.used.prompt), value(m.used.completion)
	case m.timed.prompt != nil || m.timed.completion != nil:
		m.rec.InputTokens, m.rec.OutputTokens = value(m.timed.prompt), value(m.timed.completion)
	default:
		if m.sent != nil {
			m.rec.InputTokens = (m.sent.n + 3) / 4
		}
		m.rec.OutputTokens = (m.size + 3) / 4
		if m.stream {
			m.rec.OutputTokens = m.rec.Chunks
		}
	}
	switch {
	case m.used.cached != nil:
		m.rec.CachedTokens = *m.used.cached
	case m.timed.cached != nil:
		m.rec.CachedTokens = *m.timed.cached
	}
	m.rec.CachedTokens = min(m.rec.CachedTokens, m.rec.InputTokens)
	if m.worked != nil {
		m.rec.ModelMillis = int64(math.Round(*m.worked))
	}
	if m.cost != nil {
		m.rec.CostMicros, m.rec.Cost = int64(math.Round(*m.cost*1e6)), store.CostExact
	}
}

func (m *meter) Close() error {
	if !m.done {
		m.done = true
		if m.stream {
			m.event()
		} else {
			m.pipe.Close()
			<-m.scanned
		}
		m.finish()
		m.buf = nil
	}
	return m.body.Close()
}

// statusWriter keeps the status an answer had, and still flushes a stream as it goes.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// book is the request log on its way to the store, each key's use today, for its limits, and the parts each app has
// named today. Lines are written a batch at a time, every few seconds: a power cut loses those seconds, and a request
// doesn't wait on the disk. Its day is the node's, in the node's time zone.
type book struct {
	mu      sync.Mutex
	day     string
	byKey   map[int64]*dayUse
	parts   map[string]map[string]bool
	pending []store.APIRequest
	once    sync.Once
}

type dayUse struct{ tokens, images int64 }

const (
	bookEvery   = 2 * time.Second
	bookPending = 10000 // what waits for the store at most, if it's failing
	// The parts an app may name in a day (X-Patai-Part); any more count as "other".
	partsADay = 16
)

// today starts a new day's counts when the day has turned.
func (b *book) today(day string) {
	if day != b.day {
		b.day, b.byKey, b.parts = day, map[int64]*dayUse{}, map[string]map[string]bool{}
	}
}

// used is what the key has used on the day, from the store the first time it's asked, then counted here.
func (b *book) used(st *store.Store, key int64, day string) (int64, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.today(day)
	if u, ok := b.byKey[key]; ok {
		return u.tokens, u.images, nil
	}
	tokens, images, err := st.UsedOn(day, key)
	if err != nil {
		return 0, 0, err
	}
	// What's still to be written counts as well.
	for _, r := range b.pending {
		if r.KeyID == key && r.Day == day {
			tokens += r.InputTokens + r.OutputTokens
			images += r.Images
		}
	}
	b.byKey[key] = &dayUse{tokens, images}
	return tokens, images, nil
}

// part is the part of an app a request counts towards: the name it gave, if it's one, while the app has named fewer
// than 16 today, and "other" after.
func (b *book) part(st *store.Store, day, app, name string) string {
	if name == "" {
		return ""
	}
	if !partName.MatchString(name) {
		return "other"
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.today(day)
	seen, ok := b.parts[app]
	if !ok {
		seen = map[string]bool{}
		known, err := st.PartsOn(day, app)
		if err != nil {
			log.Printf("store: %v", err)
		}
		for _, p := range known {
			seen[p] = true
		}
		for _, r := range b.pending {
			if r.App == app && r.Day == day {
				seen[r.Part] = true
			}
		}
		b.parts[app] = seen
	}
	if seen[name] {
		return name
	}
	named := 0
	for p := range seen {
		if p != "" && p != "other" {
			named++
		}
	}
	if named >= partsADay {
		return "other"
	}
	seen[name] = true
	return name
}

func (b *book) add(r store.APIRequest) {
	b.mu.Lock()
	defer b.mu.Unlock()
	// A request that began before midnight and ended after counts towards the day it began.
	if r.Day > b.day {
		b.today(r.Day)
	}
	if u, ok := b.byKey[r.KeyID]; ok && r.Day == b.day {
		u.tokens += r.InputTokens + r.OutputTokens
		u.images += r.Images
	}
	if len(b.pending) < bookPending {
		b.pending = append(b.pending, r)
	}
}

// KeepRequestLog writes the gateway's request log to the store, every few seconds, for as long as the console runs,
// and drops what's past keeping at start and every hour.
func (s *Server) KeepRequestLog() { s.book.keep(s.Store) }

const pruneEvery = time.Hour

func (b *book) keep(st *store.Store) {
	b.once.Do(func() {
		go func() {
			prune := func() {
				if err := st.PruneUse(); err != nil {
					log.Printf("request log: %v", err)
				}
			}
			prune()
			pruned := time.Now()
			for range time.Tick(bookEvery) {
				b.flush(st)
				if time.Since(pruned) >= pruneEvery {
					prune()
					pruned = time.Now()
				}
			}
		}()
	})
}

func (b *book) flush(st *store.Store) {
	b.mu.Lock()
	batch := b.pending
	b.pending = nil
	b.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	if err := st.AddAPIRequests(batch); err != nil {
		log.Printf("request log: %v", err)
		b.mu.Lock()
		if len(b.pending)+len(batch) <= bookPending {
			b.pending = append(batch, b.pending...)
		}
		b.mu.Unlock()
	}
}
