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

// The night model (docs/apps.md, At night): a service that runs one model at a time, as llama.cpp does for Chat and the
// AI API, can run another for some hours each night, such as a slower one that does better at work nobody waits on.
// The console changes to it once nothing is being answered, and back once the night is over. It keeps what it did
// tonight beside the owner's choice, so a restart in the night carries on.

// The longest the change back waits for background work, such as patbot's, before it goes ahead regardless. A person's
// answer it always waits for.
const nightGrace = 30 * time.Minute

// What the console did tonight.
const (
	nightWaiting = "waiting" // for a moment with nothing answered
	nightLoading = "loading" // its job is changing the model
	nightOn      = "on"      // the night model runs
	nightSkipped = "skipped" // not tonight: why says
	nightBack    = "back"    // the night is over, and the day's model back
)

// nightConfig is an owner's night model for one service, and what the console did about it tonight.
type nightConfig struct {
	Model string `json:"model"` // the model's file name
	From  string `json:"from"`  // HH:MM, in Zone
	To    string `json:"to"`
	Zone  string `json:"zone"`

	Night string `json:"night,omitempty"` // the start of the window this is for, RFC 3339
	State string `json:"state,omitempty"`
	Using string `json:"using,omitempty"` // the night model it changed to
	Day   string `json:"day,omitempty"`   // the model to change back to; empty if there's none
	Job   int64  `json:"job,omitempty"`   // the job changing it
	Why   string `json:"why,omitempty"`   // why tonight was skipped
	Over  string `json:"over,omitempty"`  // when the night was first seen over, with its model still to change back
}

type nightState struct {
	mu   sync.Mutex
	read bool
	by   map[string]nightConfig // by service
}

// hourOf is an HH:MM time as hours and minutes.
func hourOf(s string) (int, int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, 0, fmt.Errorf("give a time as HH:MM")
	}
	return t.Hour(), t.Minute(), nil
}

func (c nightConfig) check() error {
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
func (c nightConfig) window(now time.Time) (start, end time.Time, in bool) {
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

// nightMoment is what a step of the night needs to know about now.
type nightMoment struct {
	now        time.Time
	inUse      string // the model the service runs
	answering  int    // people's answers in flight
	background int    // background work in flight
	job        string // the state of c.Job, if there is one
	jobResult  string
}

// step is what the console does next about a service's night model: the config to keep, and the model to change to,
// if it's time.
func (c nightConfig) step(m nightMoment) (nightConfig, string) {
	start, _, in := c.window(m.now)
	tonight := start.Format(time.RFC3339)
	if c.Model != "" && in && c.Night != tonight {
		switch {
		case !c.carrying():
			// A new night: an owner who chose the model in the night gets it that night.
			c = nightConfig{Model: c.Model, From: c.From, To: c.To, Zone: c.Zone, Night: tonight, State: nightWaiting}
		case c.State == nightOn && m.inUse == c.Using && c.Using == c.Model:
			// Last night's model never went back, and runs again tonight.
			c.Night, c.Over = tonight, ""
		}
	}
	over := !in || c.Model == "" || c.Night != tonight || c.Model != c.Using
	switch c.State {
	case nightWaiting:
		if !in || c.Model == "" || c.Night != tonight {
			c.State, c.Why = nightSkipped, "the night ended first"
			return c, ""
		}
		if m.inUse == c.Model {
			// It runs already: there's nothing to go back to.
			c.State, c.Using = nightOn, c.Model
			return c, ""
		}
		if m.answering > 0 || m.background > 0 {
			return c, ""
		}
		c.State, c.Using, c.Day = nightLoading, c.Model, m.inUse
		return c, c.Model
	case nightLoading:
		switch m.job {
		case store.JobFailed:
			c.State, c.Why, c.Day = nightSkipped, m.jobResult, ""
		case store.JobSucceeded:
			c.State = nightOn
		}
		return c, ""
	case nightOn:
		if m.inUse != c.Using {
			// Someone chose another model since: that's the one that stays.
			c.State, c.Day = nightBack, ""
			return c, ""
		}
		if !over {
			return c, ""
		}
		if c.Day == "" {
			c.State = nightBack
			return c, ""
		}
		if c.Over == "" {
			c.Over = m.now.Format(time.RFC3339)
		}
		overAt, _ := time.Parse(time.RFC3339, c.Over)
		if m.answering > 0 || m.background > 0 && m.now.Before(overAt.Add(nightGrace)) {
			return c, ""
		}
		day := c.Day
		c.State, c.Day, c.Over = nightBack, "", ""
		return c, day
	}
	return c, ""
}

// carrying is whether a change for the night hasn't been undone yet.
func (c nightConfig) carrying() bool {
	return c.State == nightLoading || c.State == nightOn && c.Day != ""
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

func (c nightConfig) view(now time.Time, inUse string) *nightView {
	if c.Model == "" {
		return nil
	}
	start, end, in := c.window(now)
	v := &nightView{Model: c.Model, From: c.From, To: c.To, Zone: c.Zone, State: "day",
		Start: start.Format(time.RFC3339), End: end.Format(time.RFC3339)}
	if !in {
		return v
	}
	switch {
	case c.Night != start.Format(time.RFC3339) || c.State == nightWaiting || c.State == nightLoading:
		v.State = "switching"
	case c.State == nightOn && inUse == c.Using && c.Using == c.Model:
		v.State = "on"
	default:
		v.State, v.Why = "skipped", c.Why
	}
	return v
}

func (s *Server) nightsLocked() map[string]nightConfig {
	if !s.nights.read {
		s.nights.by = map[string]nightConfig{}
		if s.NightPath != "" {
			if data, err := os.ReadFile(s.NightPath); err == nil {
				if err := json.Unmarshal(data, &s.nights.by); err != nil {
					log.Printf("night: %v", err)
				}
			}
		}
		s.nights.read = true
	}
	return s.nights.by
}

// night is a service's night model, and false without one.
func (s *Server) night(service string) (nightConfig, bool) {
	s.nights.mu.Lock()
	defer s.nights.mu.Unlock()
	c, ok := s.nightsLocked()[service]
	return c, ok
}

// changeNight changes a service's night model under the lock, and keeps it.
func (s *Server) changeNight(service string, change func(*nightConfig)) (nightConfig, error) {
	s.nights.mu.Lock()
	defer s.nights.mu.Unlock()
	by := s.nightsLocked()
	c := by[service]
	change(&c)
	next := map[string]nightConfig{}
	for k, v := range by {
		next[k] = v
	}
	if c == (nightConfig{}) {
		delete(next, service)
	} else {
		next[service] = c
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return c, err
	}
	if s.NightPath == "" {
		return c, errors.New("no state here")
	}
	if err := durable.Write(s.NightPath, data, 0o600); err != nil {
		return c, err
	}
	s.nights.by = next
	return c, nil
}

// nightViews are the services' night models, for the status.
func (s *Server) nightViews(ctx context.Context) map[string]*nightView {
	s.nights.mu.Lock()
	by := maps.Clone(s.nightsLocked())
	s.nights.mu.Unlock()
	out := map[string]*nightView{}
	if len(by) == 0 {
		return out
	}
	v, _ := s.view(ctx)
	for service, c := range by {
		if view := c.view(time.Now(), inUse(v, service)); view != nil {
			out[service] = view
		}
	}
	return out
}

// inUse is the model a service runs, from the gateway's view.
func inUse(v *view, service string) string {
	if v == nil || len(v.models[service]) == 0 {
		return ""
	}
	return v.models[service][0]
}

// WatchNight changes each service with a night model to it, and back, as its nights come and go.
func (s *Server) WatchNight(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		s.nightTick(ctx, time.Now())
	}
}

func (s *Server) nightTick(ctx context.Context, now time.Time) {
	s.nights.mu.Lock()
	by := maps.Clone(s.nightsLocked())
	s.nights.mu.Unlock()
	if len(by) == 0 {
		return
	}
	s.views.mu.Lock()
	s.views.last = nil // the model in use, as it is now
	s.views.mu.Unlock()
	v, err := s.view(ctx)
	if err != nil {
		log.Printf("night: %v", err)
		return
	}
	for service, c := range by {
		m := nightMoment{now: now, inUse: inUse(v, service)}
		m.answering, m.background = s.working.now(service)
		if c.Job != 0 {
			if j, err := s.Store.Job(c.Job); err == nil {
				m.job, m.jobResult = j.State, j.Result
			}
		}
		next, model := c.step(m)
		if model != "" && model == next.Using && model != next.Day {
			// The night model has to be on the node: it isn't fetched in the night.
			if here, err := s.modelHere(ctx, service, model); err != nil || !here {
				next.State, next.Using, next.Day = nightSkipped, "", ""
				next.Why = "the model isn't on the node"
				model = ""
			}
		}
		if model != "" {
			j, err := s.scheduleModel(service, model, next.Night)
			if err != nil {
				log.Printf("night: %v", err)
				continue
			}
			next.Job = j
		}
		if next != c {
			if _, err := s.changeNight(service, func(stored *nightConfig) {
				// The owner's choice as it is now, with what was done tonight.
				next.Model, next.From, next.To, next.Zone = stored.Model, stored.From, stored.To, stored.Zone
				*stored = next
				if stored.Model == "" && !stored.carrying() {
					*stored = nightConfig{}
				}
			}); err != nil {
				log.Printf("night: %v", err)
			}
		}
	}
}

// scheduleModel queues the job that changes a service's model, as the schedule, once a night for each model.
func (s *Server) scheduleModel(service, model, night string) (int64, error) {
	target := service + "/" + model
	j, created, err := s.Store.CreateJob(store.Job{Kind: "model-use", Target: target, Actor: "schedule", BootID: s.BootID},
		"night:"+target+":"+night, store.Audit{BootID: s.BootID, Kind: store.KindNode, Actor: "schedule",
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

// modelHere is whether one of a service's models is downloaded, from patai-workload's status.
func (s *Server) modelHere(ctx context.Context, service, model string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, rootdWait)
	defer cancel()
	resp, err := s.Rootd.Call(ctx, rootd.Request{Verb: "workload-status"})
	if err != nil {
		return false, err
	}
	var status struct {
		Stacks []workloads.Stack `json:"stacks"`
	}
	if err := json.Unmarshal([]byte(resp.Output), &status); err != nil {
		return false, err
	}
	for _, stack := range status.Stacks {
		if stack.Name != service {
			continue
		}
		if !stack.OneModel {
			return false, errors.New("it runs more than one model")
		}
		i := slices.IndexFunc(stack.Models, func(p workloads.Part) bool { return p.Name == model })
		return i >= 0 && stack.Models[i].Here, nil
	}
	return false, nil
}

// putNight sets a service's night model, or turns it off with no model. One that runs now goes back to the day's once
// nothing is being answered.
func (s *Server) putNight(w http.ResponseWriter, r *http.Request, p *Principal) {
	service := r.PathValue("stack")
	if !s.stackExists(service) {
		fail(w, http.StatusNotFound, "not-found", "no such service")
		return
	}
	var body struct {
		Model string `json:"model"`
		From  string `json:"from"`
		To    string `json:"to"`
		Zone  string `json:"zone"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	choice := nightConfig{Model: body.Model, From: body.From, To: body.To, Zone: body.Zone}
	if body.Model != "" {
		if err := choice.check(); err != nil {
			fail(w, http.StatusBadRequest, "bad-night", err.Error())
			return
		}
		here, err := s.modelHere(r.Context(), service, body.Model)
		if err != nil {
			fail(w, http.StatusConflict, "no-night", "this service can't have a night model")
			return
		}
		if !here {
			fail(w, http.StatusConflict, "not-here", "download the model first")
			return
		}
	}
	c, err := s.changeNight(service, func(c *nightConfig) {
		if choice.Model != "" {
			c.Model, c.From, c.To, c.Zone = choice.Model, choice.From, choice.To, choice.Zone
			return
		}
		// Off: a model the night changed to goes back once nothing is being answered, and with nothing to undo
		// nothing is kept.
		c.Model = ""
		if !c.carrying() {
			*c = nightConfig{}
		}
	})
	if err != nil {
		s.failStore(w, err)
		return
	}
	target := service + "/" + body.Model
	if body.Model == "" {
		target = service + " off"
	}
	if err := s.Store.AddAudit(s.audit(r, p.Actor(), "night-model", target, "ok")); err != nil {
		log.Printf("audit: %v", err)
	}
	v, _ := s.view(r.Context())
	writeJSON(w, http.StatusOK, c.view(time.Now(), inUse(v, service)))
}

// working counts the requests in flight on each service's model through the gateway, people's and background work
// apart, so the night model changes only when it cuts nothing off.
type working struct {
	mu sync.Mutex
	by map[string]*[2]int // answering, background
}

// add counts a request on service's model until the function it returns is called.
func (wk *working) add(service string, background bool) func() {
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
	}
	wk.by[service][i]++
	wk.mu.Unlock()
	return func() {
		wk.mu.Lock()
		wk.by[service][i]--
		wk.mu.Unlock()
	}
}

func (wk *working) now(service string) (answering, background int) {
	wk.mu.Lock()
	defer wk.mu.Unlock()
	if n := wk.by[service]; n != nil {
		return n[0], n[1]
	}
	return 0, 0
}
