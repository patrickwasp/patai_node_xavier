package workloads

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The recipes and apps this repo ships: workloads/ and apps/ beside console/, and /workloads and /apps in the console's
// image build.
const (
	shipped     = "../../../workloads"
	shippedApps = "../../../apps"
)

var (
	sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)
	fileName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$`)
	envKey    = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
	envValue  = regexp.MustCompile(`^[A-Za-z0-9._:/-]{0,256}$`)
	ghcrRef   = regexp.MustCompile(`^ghcr\.io/patrickwasp/patai-[a-z0-9-]+:[A-Za-z0-9._-]+$`)
)

// mirrors is Wasupu's bucket, which holds each model whole at models/<sha256>/<name>.
const mirrors = "https://wasupu-xavier-rogue.s3.bhs.io.cloud.ovh.net/models/"

// mirrored is where the bucket holds a file pinned by its hash.
func mirrored(sha256, name string) string { return mirrors + sha256 + "/" + name }

func digest(s string) bool {
	return strings.HasPrefix(s, "sha256:") && sha256Hex.MatchString(strings.TrimPrefix(s, "sha256:"))
}

// What patai-fetch and patai-workload take on trust from the OS, held to what they'd accept, and to the recipe
// beside it.
func TestShippedManifests(t *testing.T) {
	entries, err := os.ReadDir(shipped)
	if err != nil {
		t.Fatal(err)
	}
	apps := 0
	images := map[string]ImagePin{}
	for _, entry := range entries {
		compose, err := os.ReadFile(filepath.Join(shipped, entry.Name(), "compose.yaml"))
		if !entry.IsDir() || err != nil {
			continue
		}
		name := entry.Name()
		m, err := ReadManifest(shipped, name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		// An image a node pulls from the registry by digest: every layer's size, adding up to what it downloads.
		image := m.Image
		var layers int64
		for _, layer := range image.Layers {
			if !digest(layer.Digest) || layer.Size <= 0 {
				t.Errorf("%s: layer %+v", name, layer)
			}
			layers += layer.Size
		}
		if !digest(image.ID) || !digest(image.Digest) || !ghcrRef.MatchString(image.Ref) || len(image.Layers) == 0 ||
			image.Size != layers {
			t.Errorf("%s: image %+v", name, image)
		}
		if !strings.Contains(string(compose), "\n    image: "+image.Ref+"\n") && !strings.Contains(string(compose), "\n  image: "+image.Ref+"\n") {
			t.Errorf("%s: compose.yaml doesn't build %s", name, image.Ref)
		}
		// A recipe without a Dockerfile runs another's image, and has to pin it the same.
		if other, ok := images[image.Ref]; ok && !reflect.DeepEqual(other, image) {
			t.Errorf("%s: pins %s unlike another recipe", name, image.Ref)
		}
		images[image.Ref] = image
		// Each name is one file: a model's own, or one of its files, which two models can share.
		models, files := map[string]bool{}, map[string]ModelFile{}
		for _, model := range m.Models {
			models[filepath.Join(model.Dir, model.Name)] = true
		}
		for _, model := range m.Models {
			if !fileName.MatchString(model.Name) || (model.Dir != "" && !fileName.MatchString(model.Dir)) ||
				!sha256Hex.MatchString(model.SHA256) || model.Size <= 0 || !strings.HasPrefix(model.URL, "https://") ||
				model.Mirror != "" && model.Mirror != mirrored(model.SHA256, model.Name) {
				t.Errorf("%s: model %+v", name, model)
			}
			checkNotices(t, name, model)
			// A model's files reach the server by its settings, as the path it sees them at.
			for _, file := range model.Files {
				path := filepath.Join(model.Dir, file.Name)
				if other, ok := files[path]; models[path] || ok && other != file {
					t.Errorf("%s: %s is pinned as two files", name, path)
				}
				files[path] = file
				if !fileName.MatchString(file.Name) || !sha256Hex.MatchString(file.SHA256) || file.Size <= 0 ||
					!strings.HasPrefix(file.URL, "https://") || file.Mirror != "" && file.Mirror != mirrored(file.SHA256, file.Name) ||
					file.Mirror != "" && model.Mirror == "" {
					t.Errorf("%s: %s's file %+v", name, model.Name, file)
				}
				passed := false
				for _, value := range model.Env {
					passed = passed || strings.HasSuffix(value, "/"+filepath.Join(model.Dir, file.Name))
				}
				// Or by its voices: the configuration beside a Piper voice's model, or a file a sano voice's runtime or
				// a browser reads.
				for _, voice := range m.Voices {
					uses := slices.Contains(slices.Collect(maps.Values(voice.Runtime)), file.Name) ||
						slices.Contains(slices.Collect(maps.Values(voice.Web)), file.Name)
					passed = passed || voice.Model == model.Name && (uses || file.Name == model.Name+".json")
				}
				if !passed {
					t.Errorf("%s: %s doesn't pass on %s", name, model.Name, file.Name)
				}
			}
		}
		checkVoices(t, name, m, string(compose))
		checkNetworks(t, name, string(compose), m.Person)
		// A folder on /data is backed up as it says: a Postgres one as a dump of the database its recipe makes.
		if d := m.Data; d != nil {
			// A Postgres folder keeps each cluster apart, and only one says it has one (docs/updates.md, Data across slots).
			if (d.Backup == BackupPostgres) != (d.Cluster != "") {
				t.Errorf("%s: a cluster without a Postgres folder, or the other way round", name)
			}
			// Its image runs the cluster it says, and has the binaries for the majors it says it upgrades from.
			if d.Cluster != "" {
				dockerfile, _ := os.ReadFile(filepath.Join(shipped, name, "Dockerfile"))
				upgrades := strings.Trim(fmt.Sprint(d.Upgrades), "[]")
				if !strings.Contains(string(dockerfile), "\nARG CLUSTER="+d.Cluster+"\n") ||
					!strings.Contains(string(dockerfile), "\nARG UPGRADES="+upgrades+"\n") {
					t.Errorf("%s: its Dockerfile's CLUSTER and UPGRADES aren't %s and %v", name, d.Cluster, d.Upgrades)
				}
			}
			if d.Postgres != "" {
				if other, err := ReadManifest(shipped, d.Postgres); err != nil || other.Data == nil || other.Data.Backup != BackupPostgres {
					t.Errorf("%s: its database is in %s, which isn't a Postgres service", name, d.Postgres)
				}
			}
			mount := "/data/" + name
			switch d.Backup {
			case BackupCopy, BackupLink:
				if d.Database != "" || d.User != "" {
					t.Errorf("%s: a database for a folder that isn't backed up as one", name)
				}
			case BackupPostgres:
				if !envValue.MatchString(d.Database) || !envValue.MatchString(d.User) || d.Database == "" || d.User == "" ||
					!strings.Contains(string(compose), "\n      - POSTGRES_DB="+d.Database+"\n") ||
					!strings.Contains(string(compose), "\n      - POSTGRES_USER="+d.User+"\n") {
					t.Errorf("%s: backs up a database its recipe doesn't make: %+v", name, d)
				}
				mount = "\n      - /data/" + name + ":/var/lib/postgresql\n"
			default:
				t.Errorf("%s: no backup is %q", name, d.Backup)
			}
			if d.UID <= 0 || !strings.Contains(string(compose), mount) {
				t.Errorf("%s: its folder on /data isn't mounted as its data says", name)
			}
			// A cache is a folder of its own at the top of the service's, as a backup leaves it out by name.
			for _, cache := range d.Cache {
				if cache == "" || cache == "." || cache == ".." || strings.ContainsAny(cache, "/\\\x00") ||
					d.Backup == BackupPostgres {
					t.Errorf("%s: a backup can't leave out %q", name, cache)
				}
			}
		}
		if !IsService(shipped, name) {
			continue
		}
		apps++
		if m.Title == "" {
			t.Errorf("%s: no title", name)
		}
		defaults := 0
		for _, model := range m.Models {
			if model.Title == "" {
				t.Errorf("%s: %s has no title", name, model.Name)
			}
			if model.Default {
				defaults++
			}
		}
		if len(m.Models) > 0 && defaults == 0 {
			t.Errorf("%s: no model is kept by default", name)
		}
		for _, form := range m.Model.Formats {
			if form != "gguf" && form != "safetensors" {
				t.Errorf("%s: owners' models can't be %q, which patai-fetch can't check", name, form)
			}
		}
		if m.Model.Env != "" && (!envKey.MatchString(m.Model.Env) || !strings.Contains(string(compose), "${"+m.Model.Env)) {
			t.Errorf("%s: its model goes to %s, which its recipe doesn't use", name, m.Model.Env)
		}
		if image.Unpacked <= 0 {
			t.Errorf("%s: no unpacked size, which patai-fetch needs room for", name)
		}
		// One with no HTTP has a health check of its own, which Docker runs. One run for each person answers at a path on
		// its own port on loopback, and Docker never restarts it.
		if m.Person {
			if !strings.HasPrefix(m.Ready, "/") || !strings.Contains(string(compose), "\n    restart: \"no\"\n") ||
				!strings.Contains(string(compose), "\"127.0.0.1::") {
				t.Errorf("%s: a person's own answers at %q, or isn't on loopback, or restarts", name, m.Ready)
			}
		} else if !strings.HasPrefix(m.Ready, "http://127.0.0.1:") && (m.Ready != "healthcheck" || !strings.Contains(string(compose), "\n    healthcheck:\n")) {
			t.Errorf("%s: answers at %q, not on loopback", name, m.Ready)
		}
		if _, ok := m.Profiles[m.Profile]; !ok {
			t.Errorf("%s: no profile %q", name, m.Profile)
		}
		// A setting reaches the server through the recipe: in it as ${KEY}, or passed into the container by name.
		uses := func(key string) bool {
			return strings.Contains(string(compose), "${"+key) || strings.Contains(string(compose), "\n      - "+key+"\n")
		}
		for id, profile := range m.Profiles {
			if profile.MemoryMiB <= 0 || profile.About == "" {
				t.Errorf("%s: profile %s has no budget or says nothing", name, id)
			}
			for key, value := range profile.Env {
				if !envKey.MatchString(key) || !envValue.MatchString(value) || !uses(key) {
					t.Errorf("%s: profile %s sets %s=%q, which its recipe doesn't use or can't be passed on", name, id, key, value)
				}
			}
		}
		for _, model := range m.Models {
			if len(model.Env) > 0 && m.Model.Env == "" {
				t.Errorf("%s: %s has settings, but every model runs at once", name, model.Name)
			}
			for key, value := range model.Env {
				if !envKey.MatchString(key) || !envValue.MatchString(value) || !uses(key) || key == m.Model.Env {
					t.Errorf("%s: %s sets %s=%q, which its recipe doesn't use or can't be passed on", name, model.Name, key, value)
				}
			}
		}
		checkSettings(t, name, m, uses)
		// Without the gate, Docker would start it by itself after a power cut (docs/apps.md).
		gate := "        source: /run/patai/apps/" + name + "\n"
		if !strings.Contains(string(compose), gate) || !strings.Contains(string(compose), "          create_host_path: false\n") {
			t.Errorf("%s: its server has no gate", name)
		}
	}
	if apps < 2 {
		t.Fatalf("%d apps", apps)
	}
}

// Every app names services this release has, and routes the gateway can send.
func TestShippedApps(t *testing.T) {
	apps := ReadApps(shippedApps)
	if len(apps) == 0 {
		t.Fatalf("%d apps", len(apps))
	}
	entries, _ := os.ReadDir(shippedApps)
	if len(entries) != len(apps) {
		t.Fatalf("%d folders, %d apps", len(entries), len(apps))
	}
	routes := map[string]string{}
	ports := map[int]string{}
	for _, app := range apps {
		if app.Title == "" || app.About == "" {
			t.Errorf("%s: no title or about", app.Name)
		}
		if app.UI != nil {
			if other, ok := ports[app.UI.Port]; ok {
				t.Errorf("%s: its pages are on %d, as %s's are", app.Name, app.UI.Port, other)
			}
			ports[app.UI.Port] = app.Name
			// An app with pages of its own is their version, so a new Chat pinned is a new Chat on its card.
			if m, err := ReadManifest(shipped, app.UI.Service); err != nil || app.Version == "" || app.Version != m.Version {
				t.Errorf("%s: version %q isn't its pages' %s", app.Name, app.Version, app.UI.Service)
			}
		}
		if app.Look != nil {
			checkLook(t, app)
		}
		if len(app.ServicesFor(apiNames(app.APIs))) == 0 {
			t.Errorf("%s: runs nothing", app.Name)
		}
		for _, name := range app.ServicesFor(apiNames(app.APIs)) {
			if !IsService(shipped, name) {
				t.Errorf("%s: no service %s", app.Name, name)
			}
		}
		if app.Key != "" {
			checkOwnKey(t, app)
		}
		// A service run for each person is only an app's of its own key, which says whose a request is, and nothing else.
		for _, api := range app.APIs {
			if !api.Person {
				continue
			}
			if m, err := ReadManifest(shipped, api.Service); err != nil || !m.Person || app.Key == "" || slices.Contains(app.Services, api.Service) {
				t.Errorf("%s: %s isn't a service of its own run for each person", app.Name, api.Name)
			}
		}
		// A route another API has can only be taken by one that can be off, which gives it back.
		owners := map[string]API{}
		names := map[string]bool{}
		for _, api := range app.APIs {
			if !ValidName(api.Name) || names[api.Name] || api.Title == "" || len(api.Routes) == 0 {
				t.Errorf("%s: API %+v", app.Name, api)
			}
			names[api.Name] = true
			// An app of its own key has routes of its own, which its key alone reaches.
			if app.Key != "" {
				for _, route := range api.Routes {
					if !strings.HasPrefix(route, "/") {
						t.Errorf("%s: route %s", app.Name, route)
					}
				}
				continue
			}
			for _, route := range api.Routes {
				earlier, taken := owners[route]
				if !strings.HasPrefix(route, "/v1/") || routes[route] != "" && !taken || taken && (api.Always || !earlier.Always) {
					t.Errorf("%s: route %s isn't under /v1/, or another API has it", app.Name, route)
				}
				routes[route] = app.Name + "/" + api.Name
				owners[route] = api
			}
		}
	}
}

// checkOIDCClient holds an upstream app's client of the node's OpenID provider to what the node allows
// (patai_docs notes/app-sign-in.md, Security): pages of its own, exact redirects that are its own paths or its phone
// app's own scheme, never another site; a made secret of its own unless it's public; and a back-channel path.
func checkOIDCClient(t *testing.T, app AppManifest) {
	t.Helper()
	c := app.People.OIDC
	if c == nil || app.UI == nil || len(c.Redirects) == 0 || app.People.Page != "" {
		t.Errorf("%s: an OpenID client needs pages, redirects, and no page of its own", app.Name)
		return
	}
	scheme := regexp.MustCompile(`^[a-z][a-z0-9+.-]*:/`)
	for _, uri := range append(slices.Clone(c.Redirects), c.PostLogout...) {
		own := strings.HasPrefix(uri, "/") && !strings.HasPrefix(uri, "//") && !strings.HasPrefix(uri, "/_patai/")
		phone := scheme.MatchString(uri) && !strings.HasPrefix(uri, "http:") && !strings.HasPrefix(uri, "https:")
		if !own && !phone || strings.ContainsAny(uri, "*?#") {
			t.Errorf("%s: redirect %q isn't its own path or its phone app's scheme", app.Name, uri)
		}
	}
	if c.Public == (c.Secret != "") {
		t.Errorf("%s: a client is public, or has a secret", app.Name)
	}
	if c.Secret != "" && !slices.ContainsFunc(app.Secrets, func(s Secret) bool { return s.Name == c.Secret }) {
		t.Errorf("%s: its client secret %q isn't one of its secrets", app.Name, c.Secret)
	}
	if c.Auth != "" && c.Auth != "basic" && c.Auth != "post" {
		t.Errorf("%s: auth %q", app.Name, c.Auth)
	}
	if c.Backchannel != "" && !strings.HasPrefix(c.Backchannel, "/") {
		t.Errorf("%s: back-channel %q isn't a path", app.Name, c.Backchannel)
	}
}

// checkLook holds an app's look on the node's sign-in page to data (patai_docs notes/app-sign-in.md, decision 8): an app
// with people's pages, colours as #rrggbb, one short line, and a mark that's an SVG beside the manifest with nothing in it
// that runs or reaches out: no script, event handler, foreign object, link or url() to anywhere.
func checkLook(t *testing.T, app AppManifest) {
	t.Helper()
	look := app.Look
	if app.UI == nil || app.People == nil {
		t.Errorf("%s: a look is for an app whose people sign in on its pages", app.Name)
	}
	hex := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	for _, colour := range []string{look.Accent.Light, look.Accent.Dark, look.Background.Light, look.Background.Dark} {
		if !hex.MatchString(colour) {
			t.Errorf("%s: colour %q isn't #rrggbb", app.Name, colour)
		}
	}
	if len(look.Line) > 80 || strings.ContainsAny(look.Line, "<>\n") {
		t.Errorf("%s: line %q", app.Name, look.Line)
	}
	if look.Mark == "" {
		return
	}
	if !regexp.MustCompile(`^[a-z0-9-]+\.svg$`).MatchString(look.Mark) {
		t.Errorf("%s: mark %q isn't an SVG beside the manifest", app.Name, look.Mark)
		return
	}
	data, err := os.ReadFile(filepath.Join(shippedApps, app.Name, look.Mark))
	if err != nil || len(data) > 64<<10 || !strings.Contains(string(data), "<svg") {
		t.Errorf("%s: mark %s: %v", app.Name, look.Mark, err)
		return
	}
	svg := strings.ToLower(string(data))
	for _, bad := range []*regexp.Regexp{
		regexp.MustCompile(`<script`), regexp.MustCompile(`<foreignobject`), regexp.MustCompile(`\son[a-z]+\s*=`),
		regexp.MustCompile(`href\s*=`), regexp.MustCompile(`url\(`), regexp.MustCompile(`@import`),
		regexp.MustCompile(`javascript:`), regexp.MustCompile(`<!entity`), regexp.MustCompile(`<iframe|<embed|<object`),
	} {
		if bad.MatchString(svg) {
			t.Errorf("%s: mark %s has %s", app.Name, look.Mark, bad)
		}
	}
}

// checkOwnKey holds an app with a key of its own to what patai-workload gives its services: the key and its secrets, as
// variables a recipe of its own passes on, and its pages from one of them.
func checkOwnKey(t *testing.T, app AppManifest) {
	t.Helper()
	passed := func(key string) bool {
		for _, name := range app.Services {
			compose, _ := os.ReadFile(filepath.Join(shipped, name, "compose.yaml"))
			if strings.Contains(string(compose), "${"+key+"}") || strings.Contains(string(compose), "\n      - "+key+"\n") {
				return true
			}
		}
		return false
	}
	if !envKey.MatchString(app.Key) || !passed(app.Key) {
		t.Errorf("%s: its key goes to %s, which none of its services passes on", app.Name, app.Key)
	}
	// An API the owner can turn off is one the app has to know is off, from PATAI_APIS.
	if slices.ContainsFunc(app.APIs, func(api API) bool { return !api.Always }) && !passed("PATAI_APIS") {
		t.Errorf("%s: none of its services passes on PATAI_APIS, so it can't know which of its APIs are on", app.Name)
	}
	for _, secret := range app.Secrets {
		if !regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`).MatchString(secret.Name) || !envKey.MatchString(secret.Env) || !passed(secret.Env) {
			t.Errorf("%s: secret %+v isn't one its services pass on", app.Name, secret)
		}
	}
	// People sign in to the node (patai_docs notes/people.md, 2): only the node's assertion so far, for an app with a key,
	// which reads the people and the keys with it; what's open without a person is a path or a folder.
	if p := app.People; p != nil {
		switch {
		case p.SignIn == SignInNode && (app.Key == "" || app.UI == nil || p.OIDC != nil):
			t.Errorf("%s: its people %+v sign in to the node only with pages and a key of its own", app.Name, p)
		case p.SignIn == SignInOIDC:
			checkOIDCClient(t, app)
		case p.SignIn != SignInNode && p.SignIn != SignInOIDC:
			t.Errorf("%s: its people sign in by %q", app.Name, p.SignIn)
		}
		for _, open := range p.Open {
			if !strings.HasPrefix(open, "/") || strings.HasPrefix(open, "/_patai/") {
				t.Errorf("%s: open path %q", app.Name, open)
			}
		}
		// Its own sign-in page is a page of its own, open to anyone, which the proxy sends a signed-out page to with
		// ?next=, so a plain path (patai_docs notes/app-sign-in.md, 1).
		if p.Page != "" && (!regexp.MustCompile(`^/[a-z0-9][a-z0-9/_-]*$`).MatchString(p.Page) ||
			strings.HasPrefix(p.Page, "/_patai/") || strings.HasPrefix(p.Page, "/api/")) {
			t.Errorf("%s: sign-in page %q", app.Name, p.Page)
		}
	}
	if app.UI == nil {
		return
	}
	if !slices.Contains(app.Services, app.UI.Service) || app.UI.Port <= 1024 || app.UI.Port == 18000 {
		t.Errorf("%s: its pages %+v", app.Name, app.UI)
	}
	for _, name := range app.UI.Cookies {
		if !regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`).MatchString(name) || name == "__Host-patai-session" {
			t.Errorf("%s: cookie %q", app.Name, name)
		}
	}
	for prefix := range app.UI.Routes {
		if strings.HasPrefix(prefix, "/_patai/") {
			t.Errorf("%s: /_patai/ is the node's on every origin", app.Name)
		}
	}
	for prefix, service := range app.UI.Routes {
		if !strings.HasPrefix(prefix, "/") || !strings.HasSuffix(prefix, "/") || !slices.Contains(app.Services, service) {
			t.Errorf("%s: its pages send %s to %s", app.Name, prefix, service)
		}
	}
}

// The services that reach outside the node, through patai-web. Every other stays on it but a person's computer, whose
// network the firewall lets out to the internet (docs/apps.md, The internet).
// The languages the text-to-speech service reads, each in one voice of each engine.
var languages = []string{"en", "de", "es", "fr", "it", "pl", "pt"}

// A service with voices reads them from its manifest: each one's model is pinned in the models' own folder, with the
// configuration beside a Piper one and every file a sano one's runtime and a browser read, and each language has one
// voice in each engine.
func checkVoices(t *testing.T, name string, m *Manifest, compose string) {
	t.Helper()
	if len(m.Voices) == 0 {
		return
	}
	if !strings.Contains(compose, "\n      - ./manifest.json:/etc/patai-speech/manifest.json:ro\n") {
		t.Errorf("%s: its server doesn't see its voices", name)
	}
	ids, each := map[string]bool{}, map[string]int{}
	id := regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	locale := regexp.MustCompile(`^[a-z]{2}-(?:[A-Z]{2}|419)$`)
	for _, voice := range m.Voices {
		model := slices.IndexFunc(m.Models, func(p ModelPin) bool { return p.Name == voice.Model && p.Dir == "" })
		has := func(file string) bool {
			return model >= 0 && (file == voice.Model || slices.ContainsFunc(m.Models[model].Files, func(f ModelFile) bool { return f.Name == file }))
		}
		ok := id.MatchString(voice.ID) && !ids[voice.ID] && voice.Title != "" && locale.MatchString(voice.Locale) && model >= 0
		switch voice.Engine {
		case "piper":
			ok = ok && has(voice.Model+".json") && len(voice.Runtime) == 0 && len(voice.Web) == 0
		case "sano":
			ok = ok && len(voice.Runtime) > 0 && voice.Web["meta.json"] != ""
			for _, files := range []map[string]string{voice.Runtime, voice.Web} {
				for given, stored := range files {
					ok = ok && fileName.MatchString(given) && has(stored)
				}
			}
		default:
			ok = false
		}
		if !ok {
			t.Errorf("%s: voice %+v", name, voice)
		}
		ids[voice.ID] = true
		each[voice.Engine+" "+strings.Split(voice.Locale, "-")[0]]++
	}
	for _, engine := range []string{"piper", "sano"} {
		for _, language := range languages {
			if each[engine+" "+language] != 1 {
				t.Errorf("%s: %d %s voices for %s", name, each[engine+" "+language], engine, language)
			}
		}
	}
}

var outside = []string{"agentic-api", "chat-server", "searxng"}

var sharedNetwork = regexp.MustCompile(`\n    name: ([a-z0-9-]+)\n    external: true\n`)

// checkNetworks holds a recipe to the networks patai-workload makes as they should be: each it shares is in its
// manifest, patai-web only for those above, and one there isn't on its own network as well, which Docker could make its
// way out, refused by the firewall. Every other asks nobody outside for a name.
func checkNetworks(t *testing.T, name, compose string, person bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(shipped, name, "manifest.json"))
	var m struct {
		Networks []string `json:"networks"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &m)
	}
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	web := false
	for _, found := range sharedNetwork.FindAllStringSubmatch(compose, -1) {
		if !slices.Contains(m.Networks, found[1]) {
			t.Errorf("%s: joins %s, which its manifest doesn't name", name, found[1])
		}
		web = web || found[1] == "patai-web"
	}
	if web != slices.Contains(outside, name) || web && person {
		t.Errorf("%s: on patai-web is %v", name, web)
	}
	if web && (strings.Contains(compose, "\n      default:") || strings.Contains(compose, "[default")) {
		t.Errorf("%s: on its own network beside patai-web", name)
	}
	// Docker's resolver asks the node's for any other name, from the node, where the firewall can't refuse it.
	if refused := strings.Contains(compose, "\n    dns: [192.0.2.1]\n"); refused == (web || person) {
		t.Errorf("%s: asks 192.0.2.1 for names is %v", name, refused)
	}
}

// checkSettings holds a recipe's settings to what patai-workload takes: a name, a type it knows, a default it would
// accept, and a way to the server the recipe has. A model's defaults and limits are for settings that exist.
func checkSettings(t *testing.T, name string, m *Manifest, uses func(string) bool) {
	t.Helper()
	settingName := regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	declared := map[string]Setting{}
	for _, s := range m.Settings {
		if !settingName.MatchString(s.Name) || s.Title == "" || declared[s.Name].Name != "" {
			t.Errorf("%s: setting %+v", name, s)
		}
		declared[s.Name] = s
		// A default of null is the model's own, which the server isn't told.
		if err := s.Check(s.Default, nil); s.Default != nil && err != nil {
			t.Errorf("%s: %s's default: %v", name, s.Name, err)
		}
		reaches := s.Env != "" || len(s.Envs) > 0
		if s.For == "gateway" == reaches || s.For != "" && s.For != "gateway" {
			t.Errorf("%s: %s reaches the server and the gateway, or neither", name, s.Name)
		}
		if s.Env != "" && (!envKey.MatchString(s.Env) || !uses(s.Env)) {
			t.Errorf("%s: %s sets %s, which its recipe doesn't use", name, s.Name, s.Env)
		}
		for value, env := range s.Envs {
			for key, setting := range env {
				if !envKey.MatchString(key) || !envValue.MatchString(setting) || !uses(key) {
					t.Errorf("%s: %s=%s sets %s=%q, which its recipe doesn't use or can't be passed on", name, s.Name, value, key, setting)
				}
			}
		}
	}
	for _, secret := range m.Secrets {
		if !settingName.MatchString(secret.Name) || secret.Title == "" || !envKey.MatchString(secret.Env) || !uses(secret.Env) {
			t.Errorf("%s: secret %+v isn't one its recipe passes on", name, secret)
		}
	}
	for _, model := range m.Models {
		for key, value := range model.Settings {
			s, ok := declared[key]
			if !ok {
				t.Errorf("%s: %s has a default for %s, which isn't a setting", name, model.Name, key)
			} else if err := s.Check(value, model.Limits); err != nil {
				t.Errorf("%s: %s's default for %s: %v", name, model.Name, key, err)
			}
		}
		for key := range model.Limits {
			if _, ok := declared[key]; !ok {
				t.Errorf("%s: %s has a limit for %s, which isn't a setting", name, model.Name, key)
			}
		}
	}
}

// A mirrored model has its licence beside it in the bucket, and a notice is a file in its recipe's folder, named so
// that none of a model's notices takes another's place there, nor that of one of its files.
func checkNotices(t *testing.T, app string, model ModelPin) {
	t.Helper()
	if model.Mirror == "" {
		if len(model.Notices) > 0 {
			t.Errorf("%s: %s has notices and no mirror", app, model.Name)
		}
		return
	}
	names := map[string]bool{model.Name: true}
	for _, file := range model.Files {
		names[file.Name] = true
	}
	licence := false
	for _, notice := range model.Notices {
		base := filepath.Base(notice)
		info, err := os.Stat(filepath.Join(shipped, app, notice))
		if !strings.HasPrefix(notice, "notices/") || filepath.Clean(notice) != notice || err != nil ||
			!info.Mode().IsRegular() || info.Size() == 0 || names[base] {
			t.Errorf("%s: %s's notice %s", app, model.Name, notice)
		}
		names[base] = true
		licence = licence || base == "LICENSE"
	}
	if !licence {
		t.Errorf("%s: %s is mirrored without its LICENSE", app, model.Name)
	}
}

// What a bundle and a channel's latest.json carry of the release's data (docs/updates.md, Data across slots).
func TestShippedDataFormats(t *testing.T) {
	release, err := DataFormats(shipped)
	if err != nil {
		t.Fatal(err)
	}
	if release["chat-server"].Format == nil || release["chat-postgres"].Cluster == "" {
		t.Errorf("Chat's format and cluster: %+v", release)
	}
}
