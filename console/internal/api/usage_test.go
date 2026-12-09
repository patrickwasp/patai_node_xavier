package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"patai/console/internal/store"
)

// usageOf asks the owners' usage API, grouped as by says.
func usageOf(t *testing.T, r *rig, owner, query string) usageAnswer {
	t.Helper()
	r.s.book.flush(r.s.Store)
	w := r.do("GET", "/api/v1/usage?"+query, nil, opts{cookie: owner})
	want(t, w, 200)
	var out usageAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// withPeople has an app's people sign in to the node, so a person can be given it.
func withPeople(t *testing.T, r *rig, app string) {
	t.Helper()
	path := filepath.Join(r.s.AppsPath, app, "manifest.json")
	data, _ := os.ReadFile(path)
	var m map[string]any
	json.Unmarshal(data, &m)
	m["people"] = map[string]any{"sign_in": "node"}
	data, _ = json.Marshal(m)
	os.WriteFile(path, data, 0o644)
	r.s.views = views{}
}

func TestAnAppSaysWhoACallIsForAndWhichPart(t *testing.T) {
	r := newRig(t)
	got := make(chan *http.Request, 64)
	chat := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		got <- req
		io.WriteString(w, `{"usage": {"prompt_tokens": 7, "completion_tokens": 3}, "timings": {"cache_n": 4, "prompt_n": 3,
			"predicted_n": 3, "prompt_ms": 12.4, "predicted_ms": 30.2}}`)
	})
	key := r.chatApp(t, chat, nil, http.NotFoundHandler(), true)
	withPeople(t, r, "chat")
	owner, _ := r.claim()
	ben := r.person(owner, "ben", store.RoleMember, "chat")
	cy := r.person(owner, "cy", store.RoleMember)
	ask := func(who, part string) {
		t.Helper()
		req := httptest.NewRequest("POST", "http://172.17.0.1:18000/v1/chat/completions", strings.NewReader(`{"messages": []}`))
		req.Header.Set("Authorization", "Bearer "+key)
		if who != "" {
			req.Header.Set(forHeader, who)
		}
		if part != "" {
			req.Header.Set(partHeader, part)
		}
		w := httptest.NewRecorder()
		r.s.AppsHandler().ServeHTTP(w, req)
		want(t, w, 200)
		seen := <-got
		if seen.Header.Get(forHeader) != "" || seen.Header.Get(partHeader) != "" {
			t.Fatalf("the service saw who or which part: %v", seen.Header)
		}
	}
	ask(ben, "answer")
	ask(ben, "patbot")
	ask(cy, "answer")            // without Chat: the app's own
	ask("no-such-id", "warm-up") // nobody the node knows: the app's own
	ask("", "")
	ask(ben, "Not A Part!") // not a part's name: other

	out := usageOf(t, r, owner, "by=who,part")
	if out.Total.Requests != 6 || out.Total.CachedTokens != 24 || out.Total.ModelMillis != 6*43 {
		t.Fatalf("total %+v", out.Total)
	}
	// A local model is named as its recipe names it.
	recipe := filepath.Join(r.s.RecipesPath, "llm", "manifest.json")
	data, _ := os.ReadFile(recipe)
	os.WriteFile(recipe, []byte(strings.Replace(string(data), `"name": "llm",`, `"name": "llm", "models": [{"name": "a.gguf", "title": "Model A"}],`, 1)), 0o644)
	models := usageOf(t, r, owner, "by=model,where")
	if len(models.Rows) != 1 || models.Rows[0].Model != "a.gguf" || models.Rows[0].ModelName != "Model A" || models.Rows[0].Place != store.PlaceNode {
		t.Fatalf("%+v", models.Rows)
	}
	rows := map[string]int64{}
	for _, row := range out.Rows {
		rows[row.Who.Kind+":"+row.Who.Name+":"+*row.Part] += row.Requests
	}
	wantRows := map[string]int64{"person:ben:answer": 1, "person:ben:patbot": 1, "person:ben:other": 1, "app:Chat:answer": 1,
		"app:Chat:warm-up": 1, "app:Chat:": 1}
	if fmt.Sprint(rows) != fmt.Sprint(wantRows) {
		t.Fatalf("%v", rows)
	}
	// The log names the app, never the person an app named.
	for _, line := range r.logged() {
		if line.App != "chat" || line.Key != "Chat" || line.Person != "" {
			t.Fatalf("%+v", line)
		}
	}

	// An app names at most 16 parts a day; the rest are other.
	for i := range 20 {
		ask(ben, fmt.Sprintf("p%d", i))
	}
	parts := map[string]bool{}
	for _, row := range usageOf(t, r, owner, "by=part&app=chat").Rows {
		parts[*row.Part] = true
	}
	named := 0
	for part := range parts {
		if part != "" && part != "other" {
			named++
		}
	}
	if named != partsADay || !parts["other"] {
		t.Fatalf("%d parts: %v", named, parts)
	}

	// On 443 nobody can say a call is someone else's: an owner's own call is theirs.
	dee := r.person(owner, "dee", store.RoleOwner)
	signed := r.do("POST", "/api/v1/session", map[string]string{"name": "dee", "password": password}, opts{})
	want(t, signed, 200)
	member := cookieOf(t, signed)
	w := r.do("POST", "/v1/chat/completions", map[string]any{"messages": []any{}},
		opts{cookie: member, headers: map[string]string{forHeader: ben, partHeader: "answer"}})
	want(t, w, 200)
	if seen := <-got; seen.Header.Get(forHeader) != "" {
		t.Fatalf("the service saw who: %v", seen.Header)
	}
	rows443 := usageOf(t, r, owner, "by=who,part&app=ai-api").Rows
	if len(rows443) != 1 || rows443[0].Who.Name != "dee" || *rows443[0].Part != "answer" {
		t.Fatalf("%+v", rows443)
	}

	// Removed while their requests are still to be written: those are removed people's, with no name or id.
	ask(ben, "answer")
	want(t, r.do("POST", "/v1/chat/completions", map[string]any{"messages": []any{}}, opts{cookie: member}), 200)
	<-got
	for _, who := range []struct{ uid, name string }{{ben, "ben"}, {dee, "dee"}} {
		want(t, r.do("DELETE", "/api/v1/people/"+who.uid, map[string]string{"username": who.name, "current_password": password},
			opts{cookie: owner}), 204)
	}
	for _, row := range usageOf(t, r, owner, "by=who").Rows {
		if row.Who.Kind == "person" || strings.Contains(row.Who.Ref, ben) || strings.Contains(row.Who.Ref, dee) {
			t.Fatalf("a removed person is still named: %+v", row)
		}
	}
	for _, line := range r.logged() {
		if line.Person != "" || line.Key == "dee" {
			t.Fatalf("the log still names them: %+v", line)
		}
	}
}

func TestOutsideModelsCostWhatTheServiceSaysOrTheirPrices(t *testing.T) {
	r := newRig(t)
	answer := make(chan string, 8)
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data": [{"id": "m1", "name": "Model One", "pricing": {"prompt": "0.000002",
				"completion": "0.00001", "input_cache_read": "0.0000005"}, "supported_parameters": ["tools"]},
				{"id": "m2", "name": "Model Two", "supported_parameters": ["tools"]}]}`)
			return
		}
		io.ReadAll(req.Body)
		io.WriteString(w, <-answer)
	}))
	t.Cleanup(svc.Close)
	key := r.chatApp(t, http.NotFoundHandler(), nil, http.NotFoundHandler(), false)
	r.s.OutsidePath = filepath.Join(r.dir, "outside.json")
	owner, _ := r.claim()
	want(t, r.do("PUT", "/api/v1/outside/services/lan", map[string]string{"kind": "custom", "title": "LAN", "base": svc.URL + "/v1", "key": "sk-test"}, opts{cookie: owner}), 200)
	want(t, r.do("GET", "/api/v1/outside/services/lan/catalogue", nil, opts{cookie: owner}), 200)
	want(t, r.do("PUT", "/api/v1/outside/services/lan/models", map[string]any{"models": []string{"m1", "m2"}}, opts{cookie: owner}), 200)
	want(t, r.do("PUT", "/api/v1/outside/apps", map[string]any{"apps": []string{"chat"}}, opts{cookie: owner}), 200)
	ask := func(model, said string) {
		t.Helper()
		answer <- said
		req := httptest.NewRequest("POST", "http://172.17.0.1:18000/v1/chat/completions",
			strings.NewReader(`{"model": "`+model+`", "messages": [{"role": "user", "content": "hi"}]}`))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		r.s.AppsHandler().ServeHTTP(w, req)
		want(t, w, 200)
	}
	// What the service charged, as OpenRouter says it.
	ask("lan/m1", `{"usage": {"prompt_tokens": 1000, "completion_tokens": 100, "cost": 0.0123}}`)
	// From its prices: 600 at 2, 400 from its cache at 0.5, 100 out at 10, dollars a million.
	ask("lan/m1", `{"usage": {"prompt_tokens": 1000, "completion_tokens": 100, "prompt_tokens_details": {"cached_tokens": 400}}}`)
	// No price known.
	ask("lan/m2", `{"usage": {"prompt_tokens": 10, "completion_tokens": 1}}`)

	lines := r.logged()
	if len(lines) != 3 {
		t.Fatalf("%+v", lines)
	}
	unknown, estimate, exact := lines[0], lines[1], lines[2]
	if exact.Cost != store.CostExact || exact.CostMicros != 12300 || exact.Place != "lan" || exact.ModelMillis != 0 {
		t.Fatalf("exact %+v", exact)
	}
	if estimate.Cost != store.CostEstimate || estimate.CachedTokens != 400 || estimate.CostMicros != 600*2+400/2+100*10 {
		t.Fatalf("estimate %+v", estimate)
	}
	if unknown.Cost != store.CostUnknown || unknown.CostMicros != 0 {
		t.Fatalf("unknown %+v", unknown)
	}
	out := usageOf(t, r, owner, "by=model&where=outside")
	if len(out.Rows) != 2 || out.Total.CostUSD != 0.0147 || out.Total.CostUnknown != 1 || !out.Outside {
		t.Fatalf("%+v", out)
	}
	if local := usageOf(t, r, owner, "where=node"); local.Total.Requests != 0 {
		t.Fatalf("%+v", local.Total)
	}
	// Rows name the service and model as the owner set them, with its price, and one model can be asked for.
	named := usageOf(t, r, owner, "by=model,where,who&model=lan/m1")
	if len(named.Rows) != 1 || named.Total.Requests != 2 {
		t.Fatalf("%+v", named)
	}
	row := named.Rows[0]
	if row.WhereName != "LAN" || row.ModelName != "Model One" || row.PriceIn == nil || *row.PriceIn != 2 || *row.PriceOut != 10 {
		t.Fatalf("%+v", row)
	}
	if row.Who == nil || row.Who.Kind != "app" || row.Who.Ref != store.WhoApp {
		t.Fatalf("%+v", row.Who)
	}
	if again := usageOf(t, r, owner, "model=lan/m1&who="+row.Who.Ref); again.Total.Requests != 2 {
		t.Fatalf("%+v", again.Total)
	}
	if none := usageOf(t, r, owner, "by=model&where=node"); len(none.Rows) != 0 {
		t.Fatalf("%+v", none)
	}
}

func TestTheNodesDayIsInItsTimeZone(t *testing.T) {
	r := newRig(t)
	w := r.do("POST", "/api/v1/claim", map[string]string{"code": testCode, "name": "ada", "password": password,
		"zone": "Pacific/Kiritimati"}, opts{})
	want(t, w, 201)
	owner := cookieOf(t, w)
	got := r.do("GET", "/api/v1/zone", nil, opts{cookie: owner})
	want(t, got, 200)
	if !strings.Contains(got.Body.String(), "Pacific/Kiritimati") {
		t.Fatal(got.Body.String())
	}
	// Kiritimati is 14 hours ahead, so its today is often UTC's tomorrow.
	kiritimati, _ := time.LoadLocation("Pacific/Kiritimati")
	if out := usageOf(t, r, owner, ""); out.To != store.Day(time.Now(), kiritimati) || out.Zone != "Pacific/Kiritimati" {
		t.Fatalf("%+v", out)
	}
	want(t, r.do("PUT", "/api/v1/zone", map[string]string{"zone": "Nowhere/Here"}, opts{cookie: owner}), 400)
	member := r.user(owner, "ben", store.RoleMember)
	want(t, r.do("PUT", "/api/v1/zone", map[string]string{"zone": "UTC"}, opts{cookie: member}), 403)
	want(t, r.do("GET", "/api/v1/usage", nil, opts{cookie: member}), 403)
	want(t, r.do("PUT", "/api/v1/zone", map[string]string{"zone": "America/Toronto"}, opts{cookie: owner}), 200)
	if out := usageOf(t, r, owner, "days=7"); out.Zone != "America/Toronto" {
		t.Fatalf("%+v", out)
	}
	// Twelve months: this one so far and the eleven whole ones before it.
	toronto, _ := time.LoadLocation("America/Toronto")
	now := time.Now().In(toronto)
	first := time.Date(now.Year(), now.Month()-11, 1, 0, 0, 0, 0, toronto).Format("2006-01-02")
	if out := usageOf(t, r, owner, "months=12"); out.From != first || out.To != store.Day(time.Now(), toronto) {
		t.Fatalf("%+v", out)
	}
	want(t, r.do("GET", "/api/v1/usage?months=14", nil, opts{cookie: owner}), 400)
}

func TestEmbeddingsWriteNoTokens(t *testing.T) {
	r := newRig(t)
	embed := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		io.ReadAll(req.Body)
		// No usage, as some servers answer: the vectors aren't tokens written.
		io.WriteString(w, `{"data": [{"index": 0, "embedding": [`+strings.Repeat("0.125,", 700)+`0.5]}]}`)
	})
	r.platform(t, http.NotFoundHandler(), embed, nil, "chat", "embeddings")
	owner, _ := r.claim()
	load, _ := r.key(owner, "embed", store.Limits{})
	want(t, r.do("POST", "/v1/embeddings", map[string]any{"input": "a hive at the cottage"}, opts{bearer: load, noOrigin: true}), 200)
	lines := r.logged()
	if len(lines) != 1 || lines[0].API != "embeddings" || lines[0].InputTokens == 0 || lines[0].OutputTokens != 0 {
		t.Fatalf("%+v", lines)
	}
}
