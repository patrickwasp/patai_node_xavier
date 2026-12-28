package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"patai/console/internal/store"
)

func at(t *testing.T, zone, s string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	when, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
	if err != nil {
		t.Fatal(err)
	}
	return when
}

func TestNightWindow(t *testing.T) {
	const zone = "America/Toronto"
	c := nightChoice{Model: "night.gguf", From: "23:00", To: "07:00", Zone: zone}
	for _, tc := range []struct {
		now, start, end string
		in              bool
	}{
		{"2026-12-21 23:30", "2026-12-21 23:00", "2026-12-22 07:00", true},
		{"2026-12-22 06:59", "2026-12-21 23:00", "2026-12-22 07:00", true},
		{"2026-12-22 07:00", "2026-12-22 23:00", "2026-12-23 07:00", false},
		{"2026-12-22 12:00", "2026-12-22 23:00", "2026-12-23 07:00", false},
		// Daylight saving time ends at 02:00 on 2026-11-01: the night keeps its hours, and is an hour longer.
		{"2026-11-01 03:00", "2026-10-31 23:00", "2026-11-01 07:00", true},
	} {
		start, end, in := c.window(at(t, zone, tc.now))
		if !start.Equal(at(t, zone, tc.start)) || !end.Equal(at(t, zone, tc.end)) || in != tc.in {
			t.Errorf("%s: got %v-%v %v", tc.now, start, end, in)
		}
	}
	day := nightChoice{Model: "night.gguf", From: "01:00", To: "07:00", Zone: zone}
	if _, _, in := day.window(at(t, zone, "2026-12-22 00:30")); in {
		t.Error("00:30 is before a night from 01:00")
	}
	if start, _, in := day.window(at(t, zone, "2026-12-22 08:00")); in || !start.Equal(at(t, zone, "2026-12-23 01:00")) {
		t.Errorf("after the night, the next is tomorrow's: %v", start)
	}
}

func TestNightCheck(t *testing.T) {
	good := nightChoice{Model: "night.gguf", From: "01:00", To: "07:00", Zone: "UTC"}
	if err := good.check(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []nightChoice{
		{From: "01:00", To: "07:00", Zone: "UTC"},
		{Model: "m", From: "1am", To: "07:00", Zone: "UTC"},
		{Model: "m", From: "07:00", To: "07:00", Zone: "UTC"},
		{Model: "m", From: "01:00", To: "07:00", Zone: "Nowhere/Here"},
		{Model: "m", From: "01:00", To: "07:00"},
	} {
		if bad.check() == nil {
			t.Errorf("%+v passed", bad)
		}
	}
}

// stepper runs a plan's steps in a test, as the console's watch does: each step's change, if any, and the plan after.
type stepper struct {
	t    *testing.T
	p    modelPlan
	zone string
}

func (st *stepper) step(when, inUse string, answering, background int) (string, string) {
	st.t.Helper()
	return st.stepJob(planMoment{now: at(st.t, st.zone, when), inUse: inUse, answering: answering, background: background})
}

func (st *stepper) stepJob(m planMoment) (string, string) {
	st.t.Helper()
	next, model, doing := st.p.step(m)
	if model != "" {
		next.Job = 1
	}
	st.p = next
	return model, doing
}

// done is the job's end: the model it changed to runs, or it failed and the one before still does.
func (st *stepper) done(when, inUse, failed string) (string, string) {
	st.t.Helper()
	m := planMoment{now: at(st.t, st.zone, when), inUse: inUse, job: store.JobSucceeded}
	if failed != "" {
		m.job, m.jobResult = store.JobFailed, failed
	}
	return st.stepJob(m)
}

func (st *stepper) expect(model, doing, wantModel, wantDoing string) {
	st.t.Helper()
	if model != wantModel || doing != wantDoing {
		st.t.Fatalf("got %q for %q, want %q for %q (%+v)", model, doing, wantModel, wantDoing, st.p)
	}
}

// A whole night: it waits for answers to end, changes, runs, and goes back once nothing is being answered.
func TestPlanNight(t *testing.T) {
	st := &stepper{t: t, zone: "UTC", p: modelPlan{Night: &nightChoice{Model: "night.gguf", From: "01:00", To: "07:00",
		Zone: "UTC"}}}
	model, doing := st.step("2026-12-21 23:00", "day.gguf", 0, 0)
	st.expect(model, doing, "", "")
	if st.p.Own != "day.gguf" {
		t.Fatalf("own %q", st.p.Own)
	}
	model, doing = st.step("2026-12-22 01:00", "day.gguf", 1, 0)
	st.expect(model, doing, "", "")
	if st.p.nightView(at(t, "UTC", "2026-12-22 01:00"), "day.gguf").State != "switching" {
		t.Error("apps see it switching while it waits")
	}
	model, doing = st.step("2026-12-22 01:01", "day.gguf", 0, 1)
	st.expect(model, doing, "", "")
	model, doing = st.step("2026-12-22 01:02", "day.gguf", 0, 0)
	st.expect(model, doing, "night.gguf", forNight)
	model, doing = st.stepJob(planMoment{now: at(t, "UTC", "2026-12-22 01:03"), inUse: "night.gguf", job: store.JobRunning})
	st.expect(model, doing, "", "")
	if st.p.nightView(at(t, "UTC", "2026-12-22 01:03"), "night.gguf").State != "switching" {
		t.Error("switching until its job is done")
	}
	model, doing = st.done("2026-12-22 01:04", "night.gguf", "")
	st.expect(model, doing, "", "")
	if v := st.p.nightView(at(t, "UTC", "2026-12-22 02:00"), "night.gguf"); v.State != "on" || v.End != "2026-12-22T07:00:00Z" {
		t.Errorf("view %+v", v)
	}
	model, doing = st.step("2026-12-22 06:59", "night.gguf", 0, 0)
	st.expect(model, doing, "", "")

	// The morning: a person's answer is waited for, background work only for a while.
	if st.p.nightView(at(t, "UTC", "2026-12-22 07:00"), "night.gguf").State != "day" {
		t.Error("apps see the day once the night is over")
	}
	model, doing = st.step("2026-12-22 07:00", "night.gguf", 1, 0)
	st.expect(model, doing, "", "")
	model, doing = st.step("2026-12-22 07:10", "night.gguf", 0, 1)
	st.expect(model, doing, "", "")
	model, doing = st.step("2026-12-22 07:31", "night.gguf", 0, 1)
	st.expect(model, doing, "day.gguf", forBack)
	model, doing = st.done("2026-12-22 07:32", "day.gguf", "")
	st.expect(model, doing, "", "")
	if st.p.Set != "" || st.p.Own != "day.gguf" {
		t.Fatalf("%+v", st.p)
	}
	model, doing = st.step("2026-12-22 12:00", "day.gguf", 0, 0)
	st.expect(model, doing, "", "")
	// The next night starts again.
	model, doing = st.step("2026-12-23 01:00", "day.gguf", 0, 0)
	st.expect(model, doing, "night.gguf", forNight)
}

func TestPlanNightElse(t *testing.T) {
	night := func() *stepper {
		return &stepper{t: t, zone: "UTC", p: modelPlan{Night: &nightChoice{Model: "night.gguf", From: "01:00",
			To: "07:00", Zone: "UTC"}}}
	}

	// Already the model a person chose: nothing to change, or to go back from.
	st := night()
	model, doing := st.step("2026-12-22 02:00", "night.gguf", 0, 0)
	st.expect(model, doing, "", "")
	if st.p.nightView(at(t, "UTC", "2026-12-22 02:00"), "night.gguf").State != "on" {
		t.Error("it runs")
	}
	model, doing = st.step("2026-12-22 08:00", "night.gguf", 0, 0)
	st.expect(model, doing, "", "")

	// Refused: skipped for the night, and apps carry on as by day.
	st = night()
	st.step("2026-12-22 01:00", "day.gguf", 0, 0)
	model, doing = st.done("2026-12-22 01:01", "day.gguf", "not enough memory")
	st.expect(model, doing, "", "")
	if v := st.p.nightView(at(t, "UTC", "2026-12-22 03:00"), "day.gguf"); v.State != "skipped" || v.Why != "not enough memory" {
		t.Fatalf("%+v", v)
	}
	model, doing = st.step("2026-12-22 03:00", "day.gguf", 0, 0)
	st.expect(model, doing, "", "")
	model, doing = st.step("2026-12-23 01:00", "day.gguf", 0, 0)
	st.expect(model, doing, "night.gguf", forNight)

	// Someone chose another model in the night: it stays, and is the one the next night goes back to.
	st = night()
	st.step("2026-12-22 01:00", "day.gguf", 0, 0)
	st.done("2026-12-22 01:01", "night.gguf", "")
	if v := st.p.nightView(at(t, "UTC", "2026-12-22 02:59"), "other.gguf"); v.State != "skipped" || v.Why != chose {
		t.Fatalf("the pages say so at once: %+v", v)
	}
	model, doing = st.step("2026-12-22 03:00", "other.gguf", 0, 0)
	st.expect(model, doing, "", "")
	if st.p.Own != "other.gguf" || st.p.nightView(at(t, "UTC", "2026-12-22 03:00"), "other.gguf").State != "skipped" {
		t.Fatalf("%+v", st.p)
	}
	model, doing = st.step("2026-12-23 01:00", "other.gguf", 0, 0)
	st.expect(model, doing, "night.gguf", forNight)

	// Turned off in the night: back to the person's model at once.
	st = night()
	st.step("2026-12-22 01:00", "day.gguf", 0, 0)
	st.done("2026-12-22 01:01", "night.gguf", "")
	st.p.Night = nil
	model, doing = st.step("2026-12-22 03:00", "night.gguf", 0, 0)
	st.expect(model, doing, "day.gguf", forBack)

	// The night ended before a quiet moment.
	st = night()
	st.step("2026-12-22 06:59", "day.gguf", 1, 0)
	model, doing = st.step("2026-12-22 07:00", "day.gguf", 0, 0)
	st.expect(model, doing, "", "")
}

// An app's ask: by day, over the night, refused, given back, and undone by a person's choice.
func TestPlanAsk(t *testing.T) {
	ask := func(model, since, until string) *modelAsk {
		return &modelAsk{Model: model, App: "chat", Since: stamp(at(t, "UTC", since)), Until: stamp(at(t, "UTC", until))}
	}

	// By day: it changes at a quiet moment, and back once it's over.
	st := &stepper{t: t, zone: "UTC", p: modelPlan{Own: "day.gguf"}}
	st.p.Ask = ask("slow.gguf", "2026-12-22 10:00", "2026-12-22 11:00")
	model, doing := st.step("2026-12-22 10:00", "day.gguf", 1, 0)
	st.expect(model, doing, "", "")
	if v := st.p.askView(at(t, "UTC", "2026-12-22 10:00"), "day.gguf"); v.State != "switching" {
		t.Fatalf("%+v", v)
	}
	model, doing = st.step("2026-12-22 10:01", "day.gguf", 0, 0)
	st.expect(model, doing, "slow.gguf", forAsk)
	st.done("2026-12-22 10:02", "slow.gguf", "")
	if v := st.p.askView(at(t, "UTC", "2026-12-22 10:30"), "slow.gguf"); v.State != "on" {
		t.Fatalf("%+v", v)
	}
	model, doing = st.step("2026-12-22 11:00", "slow.gguf", 0, 0)
	st.expect(model, doing, "day.gguf", forBack)
	st.done("2026-12-22 11:01", "day.gguf", "")
	if v := st.p.askView(at(t, "UTC", "2026-12-22 11:01"), "day.gguf"); v.State != "over" {
		t.Fatalf("%+v", v)
	}
	// An hour on, it's forgotten.
	st.step("2026-12-22 12:01", "day.gguf", 0, 0)
	if st.p.Ask != nil || !st.p.empty() {
		t.Fatalf("%+v", st.p)
	}

	// In the night: over the night model, and back to it after.
	st = &stepper{t: t, zone: "UTC", p: modelPlan{Night: &nightChoice{Model: "night.gguf", From: "01:00", To: "07:00",
		Zone: "UTC"}}}
	st.step("2026-12-22 00:00", "day.gguf", 0, 0)
	st.step("2026-12-22 01:00", "day.gguf", 0, 0)
	st.done("2026-12-22 01:01", "night.gguf", "")
	st.p.Ask = ask("slow.gguf", "2026-12-22 02:00", "2026-12-22 03:00")
	model, doing = st.step("2026-12-22 02:00", "night.gguf", 0, 0)
	st.expect(model, doing, "slow.gguf", forAsk)
	st.done("2026-12-22 02:01", "slow.gguf", "")
	if v := st.p.nightView(at(t, "UTC", "2026-12-22 02:30"), "slow.gguf"); v.State != "skipped" {
		t.Fatalf("%+v", v)
	}
	model, doing = st.step("2026-12-22 03:00", "slow.gguf", 0, 1)
	st.expect(model, doing, "", "")
	model, doing = st.step("2026-12-22 03:01", "slow.gguf", 0, 0)
	st.expect(model, doing, "night.gguf", forNight)
	st.done("2026-12-22 03:02", "night.gguf", "")
	model, doing = st.step("2026-12-22 07:00", "night.gguf", 0, 0)
	st.expect(model, doing, "day.gguf", forBack)

	// Refused: over, with why, and nothing changes.
	st = &stepper{t: t, zone: "UTC", p: modelPlan{Own: "day.gguf"}}
	st.p.Ask = ask("big.gguf", "2026-12-22 10:00", "2026-12-22 11:00")
	st.step("2026-12-22 10:00", "day.gguf", 0, 0)
	model, doing = st.done("2026-12-22 10:01", "day.gguf", "not enough memory")
	st.expect(model, doing, "", "")
	if v := st.p.askView(at(t, "UTC", "2026-12-22 10:02"), "day.gguf"); v.State != "over" || v.Why != "not enough memory" {
		t.Fatalf("%+v", v)
	}
	if st.p.Set != "" {
		t.Fatalf("%+v", st.p)
	}

	// Given back early: back at the next quiet moment.
	st = &stepper{t: t, zone: "UTC", p: modelPlan{Own: "day.gguf"}}
	st.p.Ask = ask("slow.gguf", "2026-12-22 10:00", "2026-12-22 18:00")
	st.step("2026-12-22 10:00", "day.gguf", 0, 0)
	st.done("2026-12-22 10:01", "slow.gguf", "")
	st.p.Ask.Until, st.p.Ask.Why = stamp(at(t, "UTC", "2026-12-22 10:30")), "given back"
	model, doing = st.step("2026-12-22 10:30", "slow.gguf", 0, 0)
	st.expect(model, doing, "day.gguf", forBack)

	// A person chose another model meanwhile: the ask is over, and theirs stays.
	st = &stepper{t: t, zone: "UTC", p: modelPlan{Own: "day.gguf"}}
	st.p.Ask = ask("slow.gguf", "2026-12-22 10:00", "2026-12-22 18:00")
	st.step("2026-12-22 10:00", "day.gguf", 0, 0)
	st.done("2026-12-22 10:01", "slow.gguf", "")
	// The pages say so as soon as the model changes, before the console's next step.
	if v := st.p.askView(at(t, "UTC", "2026-12-22 10:29"), "other.gguf"); v.State != "over" || v.Why != chose {
		t.Fatalf("%+v", v)
	}
	model, doing = st.step("2026-12-22 10:30", "other.gguf", 0, 0)
	st.expect(model, doing, "", "")
	if st.p.Own != "other.gguf" || st.p.Ask.Why != "someone chose another model" {
		t.Fatalf("%+v %+v", st.p, st.p.Ask)
	}
}

func TestWorking(t *testing.T) {
	var wk working
	done := wk.add("llama-cpp", false)
	bg := wk.add("llama-cpp", true)
	before := time.Now()
	if a, b, answered, worked := wk.now("llama-cpp"); a != 1 || b != 1 || answered.Before(before) || worked.Before(before) {
		t.Fatal(a, b, answered, worked)
	}
	if done() {
		t.Fatal("one is still in flight")
	}
	if !bg() {
		t.Fatal("that was the last")
	}
	a, b, answered, worked := wk.now("llama-cpp")
	if a != 0 || b != 0 || answered.Before(before) || worked.Before(answered) {
		t.Fatal(a, b, answered, worked)
	}
	if a, b, answered, worked := wk.now("other"); a != 0 || b != 0 || !answered.IsZero() || !worked.IsZero() {
		t.Fatal("nothing on another service", a, b, answered, worked)
	}
}

// A gap between an answer's requests, such as while it runs a tool, isn't the end of it: a change waits until
// nothing has been in flight for a while, both ways, except background work past the grace on the way back.
func TestPlanSettles(t *testing.T) {
	st := &stepper{t: t, zone: "UTC", p: modelPlan{Night: &nightChoice{Model: "night.gguf", From: "01:00", To: "07:00",
		Zone: "UTC"}, Own: "day.gguf"}}
	moment := func(when, inUse, answered, worked string) planMoment {
		m := planMoment{now: at(t, "UTC", when), inUse: inUse}
		if answered != "" {
			m.answered = at(t, "UTC", answered)
		}
		if worked != "" {
			m.worked = at(t, "UTC", worked)
		}
		return m
	}
	model, doing := st.stepJob(moment("2026-12-22 01:00", "day.gguf", "", "2026-12-22 00:59"))
	st.expect(model, doing, "", "")
	model, doing = st.stepJob(moment("2026-12-22 01:01", "day.gguf", "", "2026-12-22 00:59"))
	st.expect(model, doing, "night.gguf", forNight)
	st.done("2026-12-22 01:02", "night.gguf", "")

	// Back: a person's answer a moment ago holds it, however long.
	model, doing = st.stepJob(moment("2026-12-22 07:00", "night.gguf", "2026-12-22 06:59", "2026-12-22 06:59"))
	st.expect(model, doing, "", "")
	model, doing = st.stepJob(moment("2026-12-22 07:01", "night.gguf", "2026-12-22 06:59", "2026-12-22 07:00"))
	st.expect(model, doing, "", "")
	// Background work a moment ago holds it only within the grace.
	model, doing = st.stepJob(moment("2026-12-22 07:20", "night.gguf", "2026-12-22 06:59", "2026-12-22 07:19"))
	st.expect(model, doing, "", "")
	model, doing = st.stepJob(moment("2026-12-22 07:31", "night.gguf", "2026-12-22 06:59", "2026-12-22 07:30"))
	st.expect(model, doing, "day.gguf", forBack)
}

// An app whose Models API is on asks for a model on the node through the gateway for apps, and gives it back; one
// whose API is off can't.
func TestAppAsksForAModel(t *testing.T) {
	r := newRig(t)
	r.s.PlanPath = filepath.Join(r.dir, "model-plan.json")
	key := r.chatApp(t, http.NotFoundHandler(), http.NotFoundHandler(), http.NotFoundHandler(), false)
	manifest := filepath.Join(r.dir, "apps", "chat", "manifest.json")
	data, _ := os.ReadFile(manifest)
	os.WriteFile(manifest, []byte(strings.Replace(string(data), `"apis": [`,
		`"apis": [{"name": "models", "title": "Model switching", "service": "llm", "default": true, "routes": ["/model"]},`, 1)), 0o644)
	r.rootd.outputs["workload-status"] = `{"stacks": [{"name": "llm", "one_model": true, "models": [
		{"name": "a.gguf", "title": "A", "about": "Quick.", "size": 1, "here": true},
		{"name": "slow.gguf", "title": "Slow", "about": "Strong and slow.", "size": 2, "here": true},
		{"name": "away.gguf", "title": "Away", "size": 3}]}]}`
	do := func(method, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://172.17.0.1:18000/model", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		r.s.AppsHandler().ServeHTTP(w, req)
		return w
	}
	// Off until its API is.
	want(t, do("GET", ""), 404)
	shown := map[string]any{}
	json.Unmarshal([]byte(r.rootd.outputs["apps-shown"]), &shown)
	shown["apis"] = map[string][]string{"chat": {"models"}}
	out, _ := json.Marshal(shown)
	r.rootd.outputs["apps-shown"] = string(out)
	r.s.views = views{}

	var answer modelsAnswer
	w := do("GET", "")
	want(t, w, 200)
	json.Unmarshal(w.Body.Bytes(), &answer)
	if answer.InUse != "a.gguf" || answer.Own != "a.gguf" || len(answer.Models) != 2 || answer.Models[1].About != "Strong and slow." ||
		answer.Ask != nil {
		t.Fatalf("%s", w.Body)
	}
	want(t, do("PUT", `{"model": "away.gguf", "minutes": 60}`), 404)
	want(t, do("PUT", `{"model": "slow.gguf", "minutes": 1}`), 400)
	want(t, do("PUT", `{"model": "slow.gguf", "minutes": 600}`), 400)
	w = do("PUT", `{"model": "slow.gguf", "minutes": 60, "for": "a long report"}`)
	want(t, w, 200)
	json.Unmarshal(w.Body.Bytes(), &answer)
	if answer.Ask == nil || answer.Ask.State != "switching" || answer.Ask.App != "chat" || answer.Ask.For != "a long report" {
		t.Fatalf("%s", w.Body)
	}
	// Whoever may use the model sees that it was asked for, never what for.
	req := httptest.NewRequest("GET", "http://172.17.0.1:18000/v1/models", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	w = httptest.NewRecorder()
	r.s.AppsHandler().ServeHTTP(w, req)
	want(t, w, 200)
	if body := w.Body.String(); !strings.Contains(body, `"state":"switching"`) || strings.Contains(body, "a long report") {
		t.Fatalf("%s", body)
	}
	// The watch changes the model, as the schedule, at a quiet moment.
	r.s.planTick(t.Context(), time.Now())
	p, _ := r.s.plan("llm")
	if p.Set != "slow.gguf" || p.Doing != forAsk || p.Job == 0 {
		t.Fatalf("%+v", p)
	}
	if j, err := r.s.Store.Job(p.Job); err != nil || j.Kind != "model-use" || j.Target != "llm/slow.gguf" || j.Actor != "schedule" {
		t.Fatalf("%+v %v", j, err)
	}
	// Given back.
	w = do("DELETE", "")
	want(t, w, 200)
	json.Unmarshal(w.Body.Bytes(), &answer)
	if answer.Ask == nil || answer.Ask.State != "over" || answer.Ask.Why != "given back" {
		t.Fatalf("%s", w.Body)
	}
	trail, _ := r.s.Store.Audits(store.AuditFilter{Action: "model-ask", Limit: 10})
	asked := false
	for _, a := range trail {
		asked = asked || a.Action == "model-ask" && a.Actor == "app:chat" && a.Target == "llm/slow.gguf"
	}
	if !asked {
		t.Fatalf("%+v", trail)
	}
}
