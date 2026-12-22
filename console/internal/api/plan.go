package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"

	"patai/console/internal/durable"
	"patai/console/internal/rootd"
	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// The model plan (docs/apps.md, Changing models by themselves): a service that runs one model at a time, as llama.cpp
// does for Chat and the AI API, can run another of its models for a while without anyone choosing it by hand. Its
// owner's night model runs some hours each night, such as a slower one that does better at work nobody waits on, and
// an app whose Models API is on, such as Chat for patbot, may ask for one for a while. The console changes to it once
// nothing is being answered, and back to the model a person chose once that's over. It keeps what it did beside them,
// so a restart carries on.

// The longest the change back waits for background work, such as patbot's, before it goes ahead regardless. A person's
// answer it always waits for.
const backGrace = 30 * time.Minute

// How long nothing has to have been in flight before a change. An answer that runs a tool asks the model again a
// moment later, so the gap between its requests isn't the end of it, and a change there would cut it off.
const settle = 2 * time.Minute

// Why an ask or a night ends early when a person changes the model.
const chose = "someone chose another model"

// How long an app may ask for a model: at least a few minutes, at most a working day.
const (
	askLeast = 5 * time.Minute
	askMost  = 8 * time.Hour
)

// Why the console changes a service's model: for the night, an app's ask, or back to a person's.
const (
	forNight = "night"
	forAsk   = "ask"
	forBack  = "back"
)

// nightChoice is an owner's night model for one service.
type nightChoice struct {
	Model string `json:"model"` // the model's file name
	From  string `json:"from"`  // HH:MM, in Zone
	To    string `json:"to"`
	Zone  string `json:"zone"`
}

// modelAsk is an app's ask for one of a service's models until a time.
type modelAsk struct {
	Model    string `json:"model"`
	App      string `json:"app"`
	AppTitle string `json:"app_title"`
	For      string `json:"for,omitempty"` // what for, in the app's words
	Since    string `json:"since"`         // RFC 3339
	Until    string `json:"until"`
	Why      string `json:"why,omitempty"` // why it ended early
}

// modelPlan is what the console keeps for a service: the owner's night model, an app's ask, and what it did about them.
type modelPlan struct {
	Night *nightChoice `json:"night,omitempty"`
	Ask   *modelAsk    `json:"ask,omitempty"`

	Own   string `json:"own,omitempty"`   // the model a person chose, which it goes back to
	Set   string `json:"set,omitempty"`   // the model it changed to, while that runs or its job does
	Doing string `json:"doing,omitempty"` // what Set is for: night, ask or back
	Job   int64  `json:"job,omitempty"`   // the job changing it
	Due   string `json:"due,omitempty"`   // when going back first became due, RFC 3339
	Skip  string `json:"skip,omitempty"`  // the start of a night it doesn't run, RFC 3339
	Why   string `json:"why,omitempty"`   // why
}

type planState struct {
	mu   sync.Mutex
	read bool
	by   map[string]modelPlan // by service
	wake chan struct{}
}

// hourOf is an HH:MM time as hours and minutes.
func hourOf(s string) (int, int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, 0, fmt.Errorf("give a time as HH:MM")
	}
	return t.Hour(), t.Minute(), nil
}

func (c nightChoice) check() error {
	if c.Model == "" {
		return errors.New("choose a model")
	}
	fh, fm, err := hourOf(c.From)
	if err != nil {
		return err
	}
	th, tm, err := hourOf(c.To)
	if err != nil {
		return err
	}
	if fh == th && fm == tm {
		return errors.New("from and to can't be the same time")
	}
	if _, err := time.LoadLocation(c.Zone); err != nil || c.Zone == "" {
		return errors.New("no such time zone")
	}
	return nil
}

// window is the night that holds now, and in is true; or else the next one. A night may cross midnight, and is
// reckoned in its zone, so it keeps its hours across a change of daylight saving time.
func (c nightChoice) window(now time.Time) (start, end time.Time, in bool) {
	loc, err := time.LoadLocation(c.Zone)
	if err != nil {
		loc = time.UTC
	}
	fh, fm, _ := hourOf(c.From)
	th, tm, _ := hourOf(c.To)
	y, mo, d := now.In(loc).Date()
	var next time.Time
	for day := -1; day <= 2; day++ {
		s := time.Date(y, mo, d+day, fh, fm, 0, 0, loc)
		e := time.Date(y, mo, d+day, th, tm, 0, 0, loc)
		if !e.After(s) {
			e = time.Date(y, mo, d+day+1, th, tm, 0, 0, loc)
		}
		if !now.Before(s) && now.Before(e) {
			return s, e, true
		}
		if s.After(now) && next.IsZero() {
			next = s
			end = e
		}
	}
	return next, end, false
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseStamp(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// tonight is the start of the night that holds now, and whether its model is to run.
func (p modelPlan) tonight(now time.Time) (string, bool) {
	if p.Night == nil {
		return "", false
	}
	start, _, in := p.Night.window(now)
	return stamp(start), in && p.Skip != stamp(start)
}

// asking is whether an app's ask holds now.
func (p modelPlan) asking(now time.Time) bool {
	return p.Ask != nil && p.Ask.Why == "" && now.Before(parseStamp(p.Ask.Until))
}

// wants is the model the service is to run now, and what for: an app's ask over the night, the night over a person's.
func (p modelPlan) wants(now time.Time) (string, string) {
	if p.asking(now) {
		return p.Ask.Model, forAsk
	}
	if _, ok := p.tonight(now); ok {
		return p.Night.Model, forNight
	}
	return p.Own, forBack
}

// planMoment is what a step of the plan needs to know about now.
type planMoment struct {
	now        time.Time
	inUse      string    // the model the service runs
	answering  int       // people's answers in flight
	background int       // background work in flight
	answered   time.Time // when a person's answer was last in flight, zero if none has been
	worked     time.Time // when anything was last in flight, zero if nothing has been
	job        string    // the state of p.Job, if there is one
	jobResult  string
}

// recent says whether something was in flight less than settle ago.
func (m planMoment) recent(at time.Time) bool {
	return !at.IsZero() && m.now.Before(at.Add(settle))
}

// step is what the console does next about a service's plan: the plan to keep, and the model to change to, and what
// for, if it's time.
func (p modelPlan) step(m planMoment) (modelPlan, string, string) {
	if p.Ask != nil {
		ask := *p.Ask
		p.Ask = &ask
	}
	if p.Job != 0 {
		switch m.job {
		case store.JobFailed:
			p.Job = 0
			p.refuse(p.Doing, m.jobResult, m.now, m.inUse)
		case store.JobSucceeded:
			p.Job = 0
		default:
			return p, "", ""
		}
	}
	if p.Set != "" && m.inUse != p.Set && m.inUse != "" {
		// Someone chose another model since: that's the one that stays, until the next night.
		p.Own, p.Set, p.Doing, p.Due = m.inUse, "", "", ""
		if p.asking(m.now) {
			p.Ask.Why = chose
		}
		if night, ok := p.tonight(m.now); ok {
			p.Skip, p.Why = night, chose
		}
	}
	if p.Set == "" {
		p.Own = m.inUse
	}
	if p.Ask != nil && !p.asking(m.now) && p.Set == "" && m.now.After(parseStamp(p.Ask.Until).Add(time.Hour)) {
		p.Ask = nil
	}
	want, why := p.wants(m.now)
	if want == "" || want == m.inUse {
		if want == p.Own {
			p.Set, p.Doing, p.Due = "", "", ""
		} else {
			p.Set, p.Doing = m.inUse, why
		}
		return p, "", ""
	}
	if want != p.Own {
		// Away from a person's model only once nothing has been answered for a while, so nothing is cut off.
		if m.answering > 0 || m.background > 0 || m.recent(m.worked) {
			return p, "", ""
		}
		p.Set, p.Doing, p.Due = want, why, ""
		return p, want, why
	}
	// Back: a person's answer it always waits for, background work only for a while.
	if p.Due == "" {
		p.Due = stamp(m.now)
	}
	if m.answering > 0 || m.recent(m.answered) ||
		(m.background > 0 || m.recent(m.worked)) && m.now.Before(parseStamp(p.Due).Add(backGrace)) {
		return p, "", ""
	}
	p.Set, p.Doing, p.Due = p.Own, forBack, ""
	return p, p.Own, forBack
}

// refuse is a change that couldn't be made: the night or the ask it was for doesn't run, and the model there is stays.
func (p *modelPlan) refuse(doing, why string, now time.Time, inUse string) {
	switch doing {
	case forNight:
		if night, ok := p.tonight(now); ok {
			p.Skip, p.Why = night, why
		}
	case forAsk:
		if p.Ask != nil {
			p.Ask.Why = why
		}
	case forBack:
		// Going back failed: the model there is becomes the one it goes back to.
		log.Printf("model plan: back to %s: %s", p.Own, why)
		p.Own = inUse
	}
	p.Set, p.Doing = "", ""
	if inUse != p.Own {
		p.Set, p.Doing = inUse, doing
	}
}

// nightView is a service's night model as the console's pages and the apps see it. State is day outside the night,
// switching while the model changes for it, on while the night model runs, and skipped for a night it doesn't. Start
// and End are tonight's, or the next night's outside one.
type nightView struct {
	Model string `json:"model"`
	From  string `json:"from"`
	To    string `json:"to"`
	Zone  string `json:"zone"`
	State string `json:"state"`
	Start string `json:"start"`
	End   string `json:"end"`
	Why   string `json:"why,omitempty"`
}

func (p modelPlan) nightView(now time.Time, inUse string) *nightView {
	if p.Night == nil {
		return nil
	}
	start, end, in := p.Night.window(now)
	v := &nightView{Model: p.Night.Model, From: p.Night.From, To: p.Night.To, Zone: p.Night.Zone, State: "day",
		Start: start.Format(time.RFC3339), End: end.Format(time.RFC3339)}
	if !in {
		return v
	}
	switch {
	case p.Skip == stamp(start):
		v.State, v.Why = "skipped", p.Why
	case p.overruled(inUse):
		v.State, v.Why = "skipped", chose
	case inUse == p.Night.Model && p.Job == 0:
		v.State = "on"
	case p.asking(now):
		v.State, v.Why = "skipped", "an app asked for another model"
	default:
		v.State = "switching"
	}
	return v
}

// askView is an app's ask as the console's pages and the apps see it. State is switching until the model runs, on
// while it does, and over once it's past or ended early, with why.
type askView struct {
	Model    string `json:"model"`
	App      string `json:"app"`
	AppTitle string `json:"app_title"`
	For      string `json:"for,omitempty"`
	Since    string `json:"since"`
	Until    string `json:"until"`
	State    string `json:"state"`
	Why      string `json:"why,omitempty"`
}

func (p modelPlan) askView(now time.Time, inUse string) *askView {
	if p.Ask == nil {
		return nil
	}
	a := p.Ask
	v := &askView{Model: a.Model, App: a.App, AppTitle: a.AppTitle, For: a.For, Since: a.Since, Until: a.Until,
		State: "over", Why: a.Why}
	if p.asking(now) {
		v.State = "switching"
		if inUse == a.Model && p.Job == 0 {
			v.State = "on"
		}
		if p.overruled(inUse) {
			v.State, v.Why = "over", chose
		}
	}
	return v
}

// overruled says whether someone chose another model since the console's change, which the next step keeps: the pages
// say so at once.
func (p modelPlan) overruled(inUse string) bool {
	return p.Set != "" && p.Job == 0 && inUse != "" && inUse != p.Set
}

func (s *Server) plansLocked() map[string]modelPlan {
	if !s.plans.read {
		s.plans.by = map[string]modelPlan{}
		if s.PlanPath != "" {
			if data, err := os.ReadFile(s.PlanPath); err == nil {
				if err := json.Unmarshal(data, &s.plans.by); err != nil {
					log.Printf("model plan: %v", err)
				}
			}
		}
		s.plans.read = true
	}
	return s.plans.by
}

// plan is a service's model plan, and false without one.
func (s *Server) plan(service string) (modelPlan, bool) {
	s.plans.mu.Lock()
	defer s.plans.mu.Unlock()
	p, ok := s.plansLocked()[service]
	return p, ok
}

// empty is a plan with nothing left to do.
func (p modelPlan) empty() bool {
	return p.Night == nil && p.Ask == nil && p.Set == "" && p.Job == 0
}

// changePlan changes a service's plan under the lock, and keeps it.
func (s *Server) changePlan(service string, change func(*modelPlan)) (modelPlan, error) {
	s.plans.mu.Lock()
	defer s.plans.mu.Unlock()
	by := s.plansLocked()
	p := by[service]
	change(&p)
	next := maps.Clone(by)
	if p.empty() {
		delete(next, service)
	} else {
		next[service] = p
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return p, err
	}
	if s.PlanPath == "" {
		return p, errors.New("no state here")
	}
	if err := durable.Write(s.PlanPath, data, 0o600); err != nil {
		return p, err
	}
	s.plans.by = next
	return p, nil
}

// wakePlans has the watch look at the plans now, rather than at its next tick.
func (s *Server) wakePlans() {
	s.plans.mu.Lock()
	if s.plans.wake == nil {
		s.plans.wake = make(chan struct{}, 1)
	}
	wake := s.plans.wake
	s.plans.mu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
}

// planViews are the services' night models and apps' asks, for the status.
func (s *Server) planViews(ctx context.Context) (map[string]*nightView, map[string]*askView) {
	s.plans.mu.Lock()
	by := maps.Clone(s.plansLocked())
	s.plans.mu.Unlock()
	nights, asks := map[string]*nightView{}, map[string]*askView{}
	if len(by) == 0 {
		return nights, asks
	}
	v, _ := s.view(ctx)
	now := time.Now()
	for service, p := range by {
		if n := p.nightView(now, inUse(v, service)); n != nil {
			nights[service] = n
		}
		if a := p.askView(now, inUse(v, service)); a != nil {
			asks[service] = a
		}
	}
	return nights, asks
}

// inUse is the model a service runs, from the gateway's view.
func inUse(v *view, service string) string {
	if v == nil || len(v.models[service]) == 0 {
		return ""
	}
	return v.models[service][0]
}

// WatchPlans changes each service's model as its nights and apps' asks come and go.
func (s *Server) WatchPlans(ctx context.Context) {
	s.wakePlans()
	s.plans.mu.Lock()
	wake := s.plans.wake
	s.plans.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-time.After(30 * time.Second):
		}
		s.planTick(ctx, time.Now())
	}
}

func (s *Server) planTick(ctx context.Context, now time.Time) {
	s.plans.mu.Lock()
	by := maps.Clone(s.plansLocked())
	s.plans.mu.Unlock()
	if len(by) == 0 {
		return
	}
	s.views.mu.Lock()
	s.views.last = nil // the model in use, as it is now
	s.views.mu.Unlock()
	v, err := s.view(ctx)
	if err != nil {
		log.Printf("model plan: %v", err)
		return
	}
	for service, p := range by {
		m := planMoment{now: now, inUse: inUse(v, service)}
		m.answering, m.background, m.answered, m.worked = s.working.now(service)
		if p.Job != 0 {
			if j, err := s.Store.Job(p.Job); err == nil {
				m.job, m.jobResult = j.State, j.Result
			}
		}
		next, model, doing := p.step(m)
		if model != "" && doing != forBack {
			// A night's or an app's model has to be on the node already: it isn't fetched for them.
			if here, err := s.modelHere(ctx, service, model); err != nil || !here {
				next.refuse(doing, "the model isn't on the node", now, m.inUse)
				model = ""
			}
		}
		if model != "" {
			j, err := s.scheduleModel(service, model, doing, stamp(now))
			if err != nil {
				log.Printf("model plan: %v", err)
				continue
			}
			next.Job = j
		}
		if !planEqual(next, p) {
			if _, err := s.changePlan(service, func(stored *modelPlan) {
				// The owner's night and the app's ask as they are now, with what was done.
				next.Night, next.Ask = stored.Night, mergeAsk(stored.Ask, p.Ask, next.Ask)
				*stored = next
			}); err != nil {
				log.Printf("model plan: %v", err)
			}
		}
	}
}

// mergeAsk keeps an ask made while a step ran, or else the step's word on the one it saw.
func mergeAsk(stored, seen, stepped *modelAsk) *modelAsk {
	if !askEqual(stored, seen) {
		return stored
	}
	return stepped
}

func askEqual(a, b *modelAsk) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func planEqual(a, b modelPlan) bool {
	night := a.Night == nil && b.Night == nil || a.Night != nil && b.Night != nil && *a.Night == *b.Night
	a.Night, b.Night = nil, nil
	ask := askEqual(a.Ask, b.Ask)
	a.Ask, b.Ask = nil, nil
	return night && ask && a == b
}

// scheduleModel queues the job that changes a service's model, as the schedule.
func (s *Server) scheduleModel(service, model, doing, at string) (int64, error) {
	target := service + "/" + model
	j, created, err := s.Store.CreateJob(store.Job{Kind: "model-use", Target: target, Actor: "schedule", BootID: s.BootID},
		"plan:"+doing+":"+target+":"+at, store.Audit{BootID: s.BootID, Kind: store.KindNode, Actor: "schedule",
			Origin: "local", Source: "unit", Way: "unit", Action: "model-use", Target: target, Result: "queued"})
	if err != nil {
		return 0, err
	}
	if created {
		s.jobQueued(j)
		if s.Jobs != nil {
			s.Jobs.Wake()
		}
	}
	return j.ID, nil
}

// oneModel is a service's stack from patai-workload's status, if it runs one model at a time.
func (s *Server) oneModel(ctx context.Context, service string) (*workloads.Stack, error) {
	ctx, cancel := context.WithTimeout(ctx, rootdWait)
	defer cancel()
	resp, err := s.Rootd.Call(ctx, rootd.Request{Verb: "workload-status"})
	if err != nil {
		return nil, err
	}
	var status struct {
		Stacks []workloads.Stack `json:"stacks"`
	}
	if err := json.Unmarshal([]byte(resp.Output), &status); err != nil {
		return nil, err
	}
	for _, stack := range status.Stacks {
		if stack.Name != service {
			continue
		}
		if !stack.OneModel {
			return nil, errors.New("it runs more than one model")
		}
		return &stack, nil
	}
	return nil, errors.New("no such service")
}

// modelHere is whether one of a service's models is downloaded.
func (s *Server) modelHere(ctx context.Context, service, model string) (bool, error) {
	stack, err := s.oneModel(ctx, service)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(stack.Models, func(p workloads.Part) bool { return p.Name == model })
	return i >= 0 && stack.Models[i].Here, nil
}

// putNight sets a service's night model, or turns it off with no model. One that runs now goes back to a person's once
// nothing is being answered.
func (s *Server) putNight(w http.ResponseWriter, r *http.Request, p *Principal) {
	service := r.PathValue("stack")
	if !s.stackExists(service) {
		fail(w, http.StatusNotFound, "not-found", "no such service")
		return
	}
	var choice nightChoice
	if !readJSON(w, r, &choice) {
		return
	}
	if choice.Model != "" {
		if err := choice.check(); err != nil {
			fail(w, http.StatusBadRequest, "bad-night", err.Error())
			return
		}
		here, err := s.modelHere(r.Context(), service, choice.Model)
		if err != nil {
			fail(w, http.StatusConflict, "no-night", "this service can't have a night model")
			return
		}
		if !here {
			fail(w, http.StatusConflict, "not-here", "download the model first")
			return
		}
	}
	plan, err := s.changePlan(service, func(plan *modelPlan) {
		plan.Night = nil
		if choice.Model != "" {
			plan.Night = &choice
		}
		plan.Skip, plan.Why = "", ""
	})
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.wakePlans()
	target := service + "/" + choice.Model
	if choice.Model == "" {
		target = service + " off"
	}
	if err := s.Store.AddAudit(s.audit(r, p.Actor(), "night-model", target, "ok")); err != nil {
		log.Printf("audit: %v", err)
	}
	v, _ := s.view(r.Context())
	writeJSON(w, http.StatusOK, plan.nightView(time.Now(), inUse(v, service)))
}

// working counts the requests in flight on each service's model through the gateway, people's and background work
// apart, so the console changes a model only when it cuts nothing off.
type working struct {
	mu   sync.Mutex
	by   map[string]*[2]int       // answering, background
	last map[string]*[2]time.Time // when each last ended
}

// add counts a request on service's model until the function it returns is called, which says whether that was the
// last in flight.
func (wk *working) add(service string, background bool) func() bool {
	i := 0
	if background {
		i = 1
	}
	wk.mu.Lock()
	if wk.by == nil {
		wk.by = map[string]*[2]int{}
	}
	if wk.by[service] == nil {
		wk.by[service] = &[2]int{}
		if wk.last == nil {
			wk.last = map[string]*[2]time.Time{}
		}
		wk.last[service] = &[2]time.Time{}
	}
	wk.by[service][i]++
	wk.mu.Unlock()
	return func() bool {
		wk.mu.Lock()
		defer wk.mu.Unlock()
		wk.by[service][i]--
		wk.last[service][i] = time.Now()
		return wk.by[service][0] == 0 && wk.by[service][1] == 0
	}
}

// now says what's in flight on service's model, and when a person's answer, and anything, last was: now, while one is.
func (wk *working) now(service string) (answering, background int, answered, worked time.Time) {
	wk.mu.Lock()
	defer wk.mu.Unlock()
	n := wk.by[service]
	if n == nil {
		return 0, 0, time.Time{}, time.Time{}
	}
	at := time.Now()
	answered, worked = wk.last[service][0], wk.last[service][1]
	if n[0] > 0 {
		answered = at
	}
	if n[1] > 0 {
		worked = at
	}
	if answered.After(worked) {
		worked = answered
	}
	return n[0], n[1], answered, worked
}

// askPath is where, on the gateway for apps, an app whose Models API is on asks for one of its chat service's models
// (docs/apps.md, Asked by an app): GET says the models on the node and what runs, PUT asks for one for some minutes,
// and DELETE gives it back.
const askPath = "/model"

// modelChoice is one of a service's models on the node, as an app's agent chooses one.
type modelChoice struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	About string `json:"about,omitempty"`
	Size  int64  `json:"size"`
}

// modelsAnswer is what askPath says: the model that runs, the one a person chose, which it goes back to, the models
// on the node, and any ask and night model.
type modelsAnswer struct {
	Service string        `json:"service"`
	InUse   string        `json:"in_use"`
	Own     string        `json:"own"`
	Models  []modelChoice `json:"models"`
	Ask     *askView      `json:"ask"`
	Night   *nightView    `json:"night"`
}

func (s *Server) appModel(w http.ResponseWriter, r *http.Request, app, title, service string) {
	stack, err := s.oneModel(r.Context(), service)
	if err != nil {
		apiError(w, http.StatusConflict, "invalid_request_error", "no_models", "this service runs no models to choose from")
		return
	}
	switch r.Method {
	case http.MethodGet:
	case http.MethodPut:
		var body struct {
			Model   string `json:"model"`
			Minutes int    `json:"minutes"`
			For     string `json:"for"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			apiError(w, http.StatusBadRequest, "invalid_request_error", "bad_json", "send {model, minutes, for}")
			return
		}
		long := time.Duration(body.Minutes) * time.Minute
		if long < askLeast || long > askMost || len(body.For) > 200 {
			apiError(w, http.StatusBadRequest, "invalid_request_error", "bad_ask",
				fmt.Sprintf("ask for %d to %d minutes, with what for in 200 characters", int(askLeast.Minutes()),
					int(askMost.Minutes())))
			return
		}
		i := slices.IndexFunc(stack.Models, func(p workloads.Part) bool { return p.Name == body.Model && p.Here })
		if i < 0 {
			apiError(w, http.StatusNotFound, "invalid_request_error", "model_not_here", "no such model on the node")
			return
		}
		now := time.Now()
		if _, err := s.changePlan(service, func(p *modelPlan) {
			p.Ask = &modelAsk{Model: body.Model, App: app, AppTitle: title, For: body.For, Since: stamp(now),
				Until: stamp(now.Add(long))}
		}); err != nil {
			apiError(w, http.StatusInternalServerError, "server_error", "not_kept", "the ask couldn't be kept")
			return
		}
		s.trailAsk(r, app, title, "model-ask", service+"/"+body.Model)
		s.wakePlans()
	case http.MethodDelete:
		if _, err := s.changePlan(service, func(p *modelPlan) {
			if p.asking(time.Now()) {
				p.Ask.Until, p.Ask.Why = stamp(time.Now()), "given back"
			}
		}); err != nil {
			apiError(w, http.StatusInternalServerError, "server_error", "not_kept", "the ask couldn't be kept")
			return
		}
		s.trailAsk(r, app, title, "model-give-back", service)
		s.wakePlans()
	default:
		apiError(w, http.StatusMethodNotAllowed, "invalid_request_error", "method", "GET, PUT or DELETE")
		return
	}
	s.views.mu.Lock()
	s.views.last = nil
	s.views.mu.Unlock()
	v, _ := s.view(r.Context())
	p, _ := s.plan(service)
	now, running := time.Now(), inUse(v, service)
	answer := modelsAnswer{Service: service, InUse: running, Own: p.Own, Models: []modelChoice{},
		Ask: p.askView(now, running), Night: p.nightView(now, running)}
	if answer.Own == "" {
		answer.Own = running
	}
	for _, m := range stack.Models {
		if m.Here {
			answer.Models = append(answer.Models, modelChoice{ID: m.Name, Title: m.Title, About: m.About, Size: m.Size})
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

// trailAsk is an app's ask in the trail, as the app's.
func (s *Server) trailAsk(r *http.Request, app, title, action, target string) {
	ref := appRef(app, title)
	if err := s.Store.AddAudit(store.Audit{BootID: s.BootID, Kind: store.KindNode, Actor: ref.caller, Origin: "local",
		Source: "app", Way: "app", Action: action, Target: target, Result: "ok"}); err != nil {
		log.Printf("audit: %v", err)
	}
}
