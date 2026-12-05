package workloads

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// AppManifest is an app: what an owner turns on, made of services (docs/apps.md). Each of its APIs is served by a
// service, and runs while that API is on. Services run whatever its APIs. An app with a Key of its own reaches its
// APIs with it, through the gateway for apps: the node makes it, and passes it to the app's Services as that variable,
// with the app's own made Secrets. Its APIs are then its own, which owners' keys can't use. UI is its own web pages.
type AppManifest struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	About string `json:"about"`
	// Version is the app's own, such as Chat's release, which its pages' service has too. An app without one is the
	// node's own, such as the AI API, whose gateway is the console's: AppStatuses gives it the node's release.
	Version  string   `json:"version,omitempty"`
	APIs     []API    `json:"apis"`
	Services []string `json:"services"`
	Key      string   `json:"key,omitempty"`
	Secrets  []Secret `json:"secrets,omitempty"`
	UI       *UI      `json:"ui,omitempty"`
	// Node lets the app's key read GET /node on the gateway: the unit's id, name, certificate fingerprint and
	// addresses (docs/apps.md). No other app sees them.
	Node bool `json:"node,omitempty"`
	// People says how the app's people sign in, for an app that has people (patai_docs notes/people.md, 2).
	People *People `json:"people,omitempty"`
	// Look dresses the node's sign-in page on the app's origin in the app's identity (patai_docs
	// notes/app-sign-in.md, 1 and decision 8): data only, never code.
	Look *Look `json:"look,omitempty"`
}

// People is how an app learns who's calling. SignIn "node": the proxy signs a person in to the node, refuses one without
// the app, and sends each request on with X-Patai-Person, the node's signed assertion of who it is, which the app checks
// against GET /keys on the gateway for apps. Open are path prefixes it serves to anyone, such as its health check.
//
// Page is the app's own sign-in page, a path of its pages, served to anyone (patai_docs notes/app-sign-in.md, 1): the
// proxy sends a signed-out page there instead of the node's /_patai/sign-in, and the page signs in with the node's API on
// the app's own origin, so its look is the app's and the session is still the node's. Open has to hold what the page
// loads, such as its scripts.
type People struct {
	SignIn string   `json:"sign_in"`
	Page   string   `json:"page,omitempty"`
	Open   []string `json:"open,omitempty"`
	// OIDC is the app as a client of the node's OpenID provider, for SignIn "oidc".
	OIDC *OIDCClient `json:"oidc,omitempty"`
}

// The ways an app learns who's calling: the node's assertion on every request, or OpenID Connect with the node as the
// provider, for an upstream app that takes it (patai_docs notes/app-sign-in.md, 2), which the proxy then leaves alone.
const (
	SignInNode = "node"
	SignInOIDC = "oidc"
)

// OIDCClient is an app's client of the node's OpenID provider, made from its manifest when it's installed: the node
// registers no other. Its id is the app's name.
//
// Redirects are the app's paths, such as /auth/oidc/callback, which the node allows at each of its names on the app's
// own port, or a custom scheme its phone app comes back to, such as app.immich:///oauth-callback. PostLogout are the
// same for after signing out. Backchannel is a path of its server that takes a logout token. Public is a client with no
// secret, held to its request by PKCE alone; otherwise the app's made secret Secret is its client secret, which the node
// knows only by its SHA-256. Auth is how a confidential client sends it: "basic" (the default) or "post". Roles are claims
// of the app's own by the person's role, such as {"immich_role": {"owner": "admin", "member": "user"}}; a "groups" one is
// a list.
type OIDCClient struct {
	Redirects   []string                     `json:"redirects"`
	PostLogout  []string                     `json:"post_logout,omitempty"`
	Backchannel string                       `json:"backchannel,omitempty"`
	Public      bool                         `json:"public,omitempty"`
	Secret      string                       `json:"secret,omitempty"`
	Auth        string                       `json:"auth,omitempty"`
	Roles       map[string]map[string]string `json:"roles,omitempty"`
}

// IsOpen says whether a path is served without a person.
func (p *People) IsOpen(path string) bool {
	if p == nil {
		return true
	}
	if p.Page != "" && path == p.Page {
		return true
	}
	for _, prefix := range p.Open {
		if path == prefix || strings.HasSuffix(prefix, "/") && strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// Look is an app's identity on the node's sign-in page: its title (the manifest's), a line under it, its mark, an SVG
// file beside the manifest that the page shows as an image, and an accent and a background for light and dark, as
// #rrggbb. Nothing of the app's runs there, so a look can't read what's typed.
type Look struct {
	Line       string `json:"line,omitempty"`
	Mark       string `json:"mark,omitempty"`
	Accent     Shades `json:"accent"`
	Background Shades `json:"background"`
}

// Shades is a colour for a light page and one for a dark page.
type Shades struct {
	Light string `json:"light"`
	Dark  string `json:"dark"`
}

// SignInPage is where a signed-out page goes, coming back to next afterwards: the app's own page, or the node's.
func (p *People) SignInPage(next string) string {
	page := "/_patai/sign-in"
	if p != nil && p.Page != "" {
		page = p.Page
	}
	return page + "?next=" + url.QueryEscape(next)
}

// UI is an app's own web pages, which the console serves from one of its services on a port of their own. People sign
// in to them with the node's accounts (People). Routes sends the paths under a prefix to another of its services, such
// as an API beside the pages, so a browser sees one origin. Cookies are the names of those the app sets: a browser sends
// every cookie of a name to each of its ports, so the proxy passes an app only its own.
type UI struct {
	Port    int               `json:"port"`
	Service string            `json:"service"`
	Routes  map[string]string `json:"routes,omitempty"`
	Cookies []string          `json:"cookies,omitempty"`
}

// ServiceFor is the service a path on the app's pages goes to: the one whose route is the longest prefix of it, or the
// pages' own.
func (ui *UI) ServiceFor(path string) string {
	service, longest := ui.Service, 0
	for prefix, name := range ui.Routes {
		if strings.HasPrefix(path, prefix) && len(prefix) > longest {
			service, longest = name, len(prefix)
		}
	}
	return service
}

// API is one of an app's APIs: the service behind it, others it runs With it, and the paths the gateway sends it. A
// route ending in / is every path under it. One Always on can't be turned off, and a Default one is on until an owner
// says otherwise. A route two APIs have goes to the later one while it's on. One whose service is run for each Person,
// such as Chat's terminal, starts nothing with its app: the gateway starts a person's own when they use it.
type API struct {
	Name    string   `json:"name"`
	Title   string   `json:"title"`
	About   string   `json:"about"`
	Service string   `json:"service"`
	With    []string `json:"with,omitempty"`
	Always  bool     `json:"always,omitempty"`
	Default bool     `json:"default,omitempty"`
	Person  bool     `json:"person,omitempty"`
	Routes  []string `json:"routes"`
}

// AppStatus is an app as it stands: whether it's on, which of its APIs are, and the services that gives it.
type AppStatus struct {
	AppManifest
	On      bool     `json:"on"`
	APIsOn  []string `json:"apis_on"`
	Running []string `json:"running"`
	Missing []string `json:"missing,omitempty"` // services it names that this release doesn't have
}

// ReadApp reads an app's manifest. One that names another app isn't this one's.
func ReadApp(dir, name string) (*AppManifest, error) {
	if !appName.MatchString(name) {
		return nil, fmt.Errorf("bad app name")
	}
	data, err := os.ReadFile(filepath.Join(dir, name, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var m AppManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s/manifest.json: %w", name, err)
	}
	if m.Name != name {
		return nil, fmt.Errorf("%s/manifest.json names %q", name, m.Name)
	}
	return &m, nil
}

// ReadApps reads every app this release has, by name.
func ReadApps(dir string) []AppManifest {
	apps := []AppManifest{}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if m, err := ReadApp(dir, entry.Name()); err == nil && entry.IsDir() {
			apps = append(apps, *m)
		}
	}
	sort.Slice(apps, func(i, j int) bool { return apps[i].Name < apps[j].Name })
	return apps
}

// API finds one of the app's APIs by name.
func (m *AppManifest) API(name string) (API, bool) {
	for _, api := range m.APIs {
		if api.Name == name {
			return api, true
		}
	}
	return API{}, false
}

// ServicesFor is what the app runs with these APIs on, in order, as patai-workload has it: the services behind
// them, then the rest. A service run for each person isn't one.
func (m *AppManifest) ServicesFor(on []string) []string {
	names := []string{}
	add := func(name string) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, api := range m.APIs {
		if !api.Person && (api.Always || slices.Contains(on, api.Name)) {
			add(api.Service)
			for _, name := range api.With {
				add(name)
			}
		}
	}
	for _, name := range m.Services {
		add(name)
	}
	return names
}

// Shown is what patai-workload show says: the apps on, each app's APIs that are on, the services that gives, and
// each service's models. Used are the secrets given once that a service has used, and Keys each app's own key, as its
// SHA-256 in hex.
type Shown struct {
	Chosen   []string                   `json:"chosen"`
	APIs     map[string][]string        `json:"apis"`
	Services []string                   `json:"services"`
	Models   map[string]Library         `json:"models"`
	Settings map[string]Settings        `json:"settings"`
	Secrets  map[string]map[string]bool `json:"secrets"`
	Used     map[string][]string        `json:"used"`
	Keys     map[string]string          `json:"keys"`
	// OIDC is each app's OpenID client secret, as its SHA-256, once it's been made.
	OIDC   map[string]string   `json:"oidc"`
	People map[string][]string `json:"people"` // each service run for each person: the people whose runs
	Memory *Memory             `json:"memory"`
}

// AppStatuses puts each app this release has together with what's chosen. An app without a version of its own has
// the release's.
func AppStatuses(dir, recipes, release string, shown Shown) []AppStatus {
	list := []AppStatus{}
	for _, m := range ReadApps(dir) {
		app := AppStatus{AppManifest: m, On: slices.Contains(shown.Chosen, m.Name), APIsOn: shown.APIs[m.Name]}
		if app.Version == "" {
			app.Version = release
		}
		if app.APIsOn == nil {
			app.APIsOn = []string{}
		}
		app.Running = m.ServicesFor(app.APIsOn)
		for _, name := range m.ServicesFor(apiNames(m.APIs)) {
			if !IsService(recipes, name) {
				app.Missing = append(app.Missing, name)
			}
		}
		if app.APIs == nil {
			app.APIs = []API{}
		}
		list = append(list, app)
	}
	return list
}

func apiNames(apis []API) []string {
	names := []string{}
	for _, api := range apis {
		names = append(names, api.Name)
	}
	return names
}
