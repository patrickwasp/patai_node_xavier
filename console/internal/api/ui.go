package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"patai/console/internal/store"
)

// The console's pages (console/web): a SvelteKit app built to static files and embedded in patai-api. Its files are
// under /_patai/app/, sent compressed as built (Brotli or gzip beside each one) and cached for good, as their names
// change with their content. Every page is index.html with its first data in it: who the node is, who's signed in, and
// the answers the page shows first, made by this server's own handlers, so a page paints whole with no wait
// (patai_docs design/node-ui/plan.md, rule 1).

const (
	// bootstrapMark is where in index.html the first data goes (console/web/src/app.html).
	bootstrapMark = "<!--__CONSOLE_BOOTSTRAP__-->"
	// appDir is the build's own files (svelte.config.js, kit.appDir).
	appDir = "_patai/app/"
	// routesFile says which GETs each page shows first (console/web/src/lib/routes.json, copied into the build).
	routesFile = appDir + "routes.json"
)

// pageCSP is every page's policy. Scripts are the build's files and the one inline script that starts the app, by its
// hash; the data in the page is JSON, which never runs. Styles allow inline ones: components position menus with them.
const pageCSP = "default-src 'self'; script-src 'self'%s; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// uiState is index.html, read once: the parts either side of the data, the policy with its scripts' hashes, and the
// routes' first GETs.
type uiState struct {
	once       sync.Once
	head, tail []byte
	csp        string
	routes     uiRoutes
}

// uiRoutes is routes.json: GETs every signed-in page shows first, those only an owner's do (the bar's count and the
// network banner), and each page's own, by its path with a trailing slash. A {name} in a GET is the page's query
// parameter of that name, or the segment a [name] stands for in the page's path, such as /apps/[app]/. Fonts are those
// every page uses at once, which go with the page.
type uiRoutes struct {
	Fonts  []string            `json:"fonts"`
	All    []string            `json:"all"`
	Owner  []string            `json:"owner"`
	Pages  map[string][]string `json:"pages"`
	Public map[string][]string `json:"public"` // pages anyone may open, signed in or not, and what they show first
}

var inlineScript = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

func (s *Server) loadUI() *uiState {
	u := &s.ui
	u.once.Do(func() {
		index, err := fs.ReadFile(s.UI, "index.html")
		if err != nil {
			log.Printf("ui: %v", err)
			return
		}
		if data, err := fs.ReadFile(s.UI, routesFile); err == nil {
			if err := json.Unmarshal(data, &u.routes); err != nil {
				log.Printf("ui: %s: %v", routesFile, err)
			}
		}
		// The fonts every page uses at once are asked for before the CSS that names them is in, so text never changes
		// face after it's drawn. Only those the build names, and that it has.
		var preload strings.Builder
		for _, font := range u.routes.Fonts {
			name := strings.TrimPrefix(font, "/")
			if !strings.HasPrefix(name, appDir) || !strings.HasSuffix(name, ".woff2") {
				continue
			}
			if _, err := fs.Stat(s.UI, name); err == nil {
				preload.WriteString(`<link rel="preload" href="/` + name + `" as="font" type="font/woff2" crossorigin>`)
			}
		}
		head, tail, found := bytes.Cut(index, []byte(bootstrapMark))
		if !found {
			head, tail = index, nil
		}
		if i := bytes.Index(head, []byte("<head>")); i >= 0 && preload.Len() > 0 {
			head = append(append(append([]byte{}, head[:i+len("<head>")]...), preload.String()...), head[i+len("<head>"):]...)
		}
		u.head = head
		u.tail = tail
		var hashes strings.Builder
		for _, m := range inlineScript.FindAllSubmatch(index, -1) {
			sum := sha256.Sum256(m[1])
			hashes.WriteString(" 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'")
		}
		u.csp = strings.Replace(pageCSP, "%s", hashes.String(), 1)
	})
	return u
}

// pages serves the build's files, and every other GET a page with its first data.
func (s *Server) pages() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" && name != "index.html" && !strings.HasSuffix(name, ".br") && !strings.HasSuffix(name, ".gz") {
			if info, err := fs.Stat(s.UI, name); err == nil && !info.IsDir() {
				s.asset(w, r, name)
				return
			}
		}
		s.page(w, r)
	})
}

// uiAsset is /_patai/app/: the build's own files, and nothing else under it.
func (s *Server) uiAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if !strings.HasPrefix(name, appDir) || strings.HasSuffix(name, ".br") || strings.HasSuffix(name, ".gz") {
		http.NotFound(w, r)
		return
	}
	if info, err := fs.Stat(s.UI, name); err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	s.asset(w, r, name)
}

// accepts says whether a request's Accept-Encoding takes coding, without q=0.
func accepts(r *http.Request, coding string) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		token, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(token), coding) {
			continue
		}
		q := strings.ReplaceAll(strings.TrimSpace(params), " ", "")
		return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
	}
	return false
}

// contentType is a file's type by its own name, never its compressed one's.
func contentType(name string) string {
	switch path.Ext(name) {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	case ".html":
		return "text/html; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".webmanifest":
		return "application/manifest+json"
	}
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		return t
	}
	return "application/octet-stream"
}

// asset sends one of the build's files: Brotli or gzip as built, when the browser takes it, or as it is.
func (s *Server) asset(w http.ResponseWriter, r *http.Request, name string) {
	h := w.Header()
	h.Set("Content-Type", contentType(name))
	h.Set("Vary", "Accept-Encoding")
	h.Set("X-Content-Type-Options", "nosniff")
	switch {
	case strings.HasPrefix(name, appDir+"immutable/"):
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	case name == appDir+"version.json" || name == routesFile:
		h.Set("Cache-Control", "no-cache")
	default:
		h.Set("Cache-Control", "public, max-age=3600")
	}
	send := name
	for _, c := range []struct{ coding, ext string }{{"br", ".br"}, {"gzip", ".gz"}} {
		if !accepts(r, c.coding) {
			continue
		}
		if info, err := fs.Stat(s.UI, name+c.ext); err == nil && !info.IsDir() {
			send = name + c.ext
			h.Set("Content-Encoding", c.coding)
			break
		}
	}
	f, err := s.UI.Open(send)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	if rs, ok := f.(io.ReadSeeker); ok {
		// No range on a compressed file: its byte ranges aren't the file's.
		if send != name {
			r.Header.Del("Range")
		}
		http.ServeContent(w, r, "", time.Time{}, rs)
		return
	}
	io.Copy(w, f)
}

// bootstrap is the first data a page carries: who the node is, and each first GET's answer or refusal, by its path.
type bootstrap struct {
	Identity map[string]any             `json:"identity"`
	Data     map[string]json.RawMessage `json:"data"`
	Errors   map[string]bootFailure     `json:"errors,omitempty"`
}

type bootFailure struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
}

// pagePath is a page's path as routes.json has it: with one trailing slash.
func pagePath(p string) string {
	p = path.Clean("/" + p)
	if p == "/" {
		return p
	}
	return p + "/"
}

// signInAddress is the node's sign-in page, coming back to where r asked for.
func signInAddress(r *http.Request) string {
	return "/_patai/sign-in/?next=" + url.QueryEscape(r.URL.RequestURI())
}

// page is index.html with its first data. A page that can't be shown to this visitor is sent where it can: an
// unclaimed node to its claim, and someone signed out, or who must choose a password or set up two-step sign-in, to the
// sign-in page, before any script runs.
func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	u := s.loadUI()
	if u.head == nil {
		http.Error(w, "the console's pages are missing", http.StatusInternalServerError)
		return
	}
	at := pagePath(r.URL.Path)
	boot := bootstrap{Identity: s.identityOf(), Data: map[string]json.RawMessage{}}
	state, _ := boot.Identity["state"].(string)

	gets, public := u.routes.Public[at]
	query := r.URL.Query()
	switch {
	case state == "unclaimed" && at != "/claim/":
		http.Redirect(w, r, "/claim/", http.StatusSeeOther)
		return
	case state != "claimed" || public:
	default:
		p := s.principal(r)
		if p == nil || p.Kind != "session" || p.MustChange || p.TwoStepSetup {
			http.Redirect(w, r, signInAddress(r), http.StatusSeeOther)
			return
		}
		gets = append([]string{}, u.routes.All...)
		if p.has(store.RoleOwner) {
			gets = append(gets, u.routes.Owner...)
		}
		own, params := u.routes.page(at)
		gets = append(gets, own...)
		query = withParams(query, params)
	}
	if state == "claimed" || at == "/claim/" {
		s.firstGets(r, gets, query, &boot)
	}

	data, err := json.Marshal(boot)
	if err != nil {
		http.Error(w, "the page couldn't be made", http.StatusInternalServerError)
		return
	}
	var body bytes.Buffer
	body.Grow(len(u.head) + len(data) + len(u.tail) + 80)
	body.Write(u.head)
	if u.tail != nil {
		body.WriteString(`<script id="__CONSOLE_BOOTSTRAP__" type="application/json">`)
		body.Write(data)
		body.WriteString(`</script>`)
		body.Write(u.tail)
	}

	setPageHeaders(w)
	h := w.Header()
	h.Set("Content-Security-Policy", u.csp)
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Vary", "Accept-Encoding, Cookie")
	if r.Method == http.MethodHead {
		return
	}
	if accepts(r, "gzip") {
		h.Set("Content-Encoding", "gzip")
		zw, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
		zw.Write(body.Bytes())
		zw.Close()
		return
	}
	w.Write(body.Bytes())
}

// identityOf is GET /api/identity's answer.
func (s *Server) identityOf() map[string]any {
	return map[string]any{
		"product":      "patai",
		"name":         s.Hostname,
		"release":      s.Release,
		"api_versions": []string{"v1"},
		"state":        s.State(),
		"fault":        s.Fault,
		"fingerprint":  s.Fingerprint,
		"hardware":     s.Target.Hardware,
	}
}

// firstGets asks this server's own handlers for a page's first GETs, as the browser would, with its cookie, all at
// once. Each is answered from memory (rootd.Kept), so this takes milliseconds.
func (s *Server) firstGets(r *http.Request, gets []string, query url.Values, boot *bootstrap) {
	type answer struct {
		path   string
		status int
		body   []byte
	}
	seen := map[string]bool{}
	results := make(chan answer, len(gets))
	asked := 0
	for _, get := range gets {
		get = fillQuery(get, query)
		if seen[get] || !(strings.HasPrefix(get, "/api/") || strings.HasPrefix(get, "/_patai/api/")) {
			continue
		}
		seen[get] = true
		asked++
		go func(get string) {
			sub := httptest.NewRequestWithContext(r.Context(), http.MethodGet, get, nil)
			sub.Host = r.Host
			sub.RemoteAddr = r.RemoteAddr
			if cookie := r.Header.Get("Cookie"); cookie != "" {
				sub.Header.Set("Cookie", cookie)
			}
			sub.Header.Set("Accept", "application/json")
			rec := httptest.NewRecorder()
			s.mux.ServeHTTP(rec, sub)
			results <- answer{get, rec.Code, rec.Body.Bytes()}
		}(get)
	}
	for range asked {
		a := <-results
		if a.status >= 200 && a.status < 300 && json.Valid(a.body) {
			boot.Data[a.path] = bytes.TrimSpace(a.body)
			continue
		}
		var refusal struct {
			Code string `json:"code"`
		}
		json.Unmarshal(a.body, &refusal)
		if boot.Errors == nil {
			boot.Errors = map[string]bootFailure{}
		}
		boot.Errors[a.path] = bootFailure{Status: a.status, Code: refusal.Code}
	}
}

// page is a signed-in page's own GETs, by its path: the page of that path, or else one whose path has a [name] for a
// segment, such as /apps/[app]/, which then gives {name} its value. A page of the exact path wins, then the one with the
// fewest such segments.
func (r uiRoutes) page(at string) ([]string, map[string]string) {
	if gets, ok := r.Pages[at]; ok {
		return gets, nil
	}
	var best []string
	var bestParams map[string]string
	for pattern, gets := range r.Pages {
		if !strings.Contains(pattern, "[") {
			continue
		}
		if params, ok := matchPage(pattern, at); ok && (bestParams == nil || len(params) < len(bestParams)) {
			best, bestParams = gets, params
		}
	}
	return best, bestParams
}

// matchPage says whether a page's path, such as /apps/[app]/people/, is a path's, and what each [name] is in it.
func matchPage(pattern, at string) (map[string]string, bool) {
	want := strings.Split(strings.Trim(pattern, "/"), "/")
	have := strings.Split(strings.Trim(at, "/"), "/")
	if len(want) != len(have) {
		return nil, false
	}
	params := map[string]string{}
	for i, part := range want {
		if strings.HasPrefix(part, "[") && strings.HasSuffix(part, "]") {
			if have[i] == "" {
				return nil, false
			}
			params[part[1:len(part)-1]] = have[i]
			continue
		}
		if part != have[i] {
			return nil, false
		}
	}
	return params, true
}

// withParams is a page's query with its path's [name]s in it, which win over the query's own.
func withParams(query url.Values, params map[string]string) url.Values {
	if len(params) == 0 {
		return query
	}
	out := url.Values{}
	for k, v := range query {
		out[k] = v
	}
	for k, v := range params {
		out.Set(k, v)
	}
	return out
}

var queryName = regexp.MustCompile(`\{([a-z_]+)(\??)\}`)

// fillQuery puts a page's query parameters into a GET: {name} becomes the page's ?name=, escaped. A GET that needs one
// the page hasn't got isn't asked; {name?} may be empty.
func fillQuery(get string, query url.Values) string {
	missing := false
	out := queryName.ReplaceAllStringFunc(get, func(m string) string {
		parts := queryName.FindStringSubmatch(m)
		v := query.Get(parts[1])
		if v == "" && parts[2] == "" {
			missing = true
		}
		return url.QueryEscape(v)
	})
	if missing {
		return ""
	}
	return out
}
