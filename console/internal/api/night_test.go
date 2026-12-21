package api

import (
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
	c := nightConfig{Model: "night.gguf", From: "23:00", To: "07:00", Zone: zone}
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
	day := nightConfig{Model: "night.gguf", From: "01:00", To: "07:00", Zone: zone}
	if _, _, in := day.window(at(t, zone, "2026-12-22 00:30")); in {
		t.Error("00:30 is before a night from 01:00")
	}
	if start, _, in := day.window(at(t, zone, "2026-12-22 08:00")); in || !start.Equal(at(t, zone, "2026-12-23 01:00")) {
		t.Errorf("after the night, the next is tomorrow's: %v", start)
	}
}

func TestNightCheck(t *testing.T) {
	good := nightConfig{Model: "night.gguf", From: "01:00", To: "07:00", Zone: "UTC"}
	if err := good.check(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []nightConfig{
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

// A whole night: it waits for answers to end, changes, runs, and goes back once nothing is being answered.
func TestNightStep(t *testing.T) {
	const zone = "UTC"
	c := nightConfig{Model: "night.gguf", From: "01:00", To: "07:00", Zone: zone}
	moment := func(when, inUse string, answering, background int) nightMoment {
		return nightMoment{now: at(t, zone, when), inUse: inUse, answering: answering, background: background}
	}
	expect := func(c nightConfig, model, wantModel, wantState string) {
		t.Helper()
		if model != wantModel || c.State != wantState {
			t.Fatalf("got %q %q, want %q %q (%+v)", model, c.State, wantModel, wantState, c)
		}
	}

	c, model := c.step(moment("2026-12-21 23:00", "day.gguf", 0, 0))
	expect(c, model, "", "")
	c, model = c.step(moment("2026-12-22 01:00", "day.gguf", 1, 0))
	expect(c, model, "", nightWaiting)
	if c.view(at(t, zone, "2026-12-22 01:00"), "day.gguf").State != "switching" {
		t.Error("apps see it switching while it waits")
	}
	c, model = c.step(moment("2026-12-22 01:01", "day.gguf", 0, 1))
	expect(c, model, "", nightWaiting)
	c, model = c.step(moment("2026-12-22 01:02", "day.gguf", 0, 0))
	expect(c, model, "night.gguf", nightLoading)
	if c.Day != "day.gguf" {
		t.Fatalf("it goes back to %q", c.Day)
	}
	c.Job = 7
	c, model = c.step(nightMoment{now: at(t, zone, "2026-12-22 01:03"), inUse: "night.gguf", job: store.JobRunning})
	expect(c, model, "", nightLoading)
	c, model = c.step(nightMoment{now: at(t, zone, "2026-12-22 01:04"), inUse: "night.gguf", job: store.JobSucceeded})
	expect(c, model, "", nightOn)
	if v := c.view(at(t, zone, "2026-12-22 02:00"), "night.gguf"); v.State != "on" || v.End != "2026-12-22T07:00:00Z" {
		t.Errorf("view %+v", v)
	}
	c, model = c.step(moment("2026-12-22 06:59", "night.gguf", 0, 0))
	expect(c, model, "", nightOn)

	// The morning: a person's answer is waited for, background work only for a while.
	if c.view(at(t, zone, "2026-12-22 07:00"), "night.gguf").State != "day" {
		t.Error("apps see the day once the night is over")
	}
	c, model = c.step(moment("2026-12-22 07:00", "night.gguf", 1, 0))
	expect(c, model, "", nightOn)
	c, model = c.step(moment("2026-12-22 07:10", "night.gguf", 0, 1))
	expect(c, model, "", nightOn)
	c, model = c.step(moment("2026-12-22 07:31", "night.gguf", 0, 1))
	expect(c, model, "day.gguf", nightBack)
	c, model = c.step(moment("2026-12-22 12:00", "day.gguf", 0, 0))
	expect(c, model, "", nightBack)
	// The next night starts again.
	c, model = c.step(moment("2026-12-23 01:00", "day.gguf", 0, 0))
	expect(c, model, "night.gguf", nightLoading)
}

func TestNightStepElse(t *testing.T) {
	const zone = "UTC"
	base := nightConfig{Model: "night.gguf", From: "01:00", To: "07:00", Zone: zone}
	m := func(when, inUse string) nightMoment { return nightMoment{now: at(t, zone, when), inUse: inUse} }

	// Already in use: nothing to go back to.
	c, model := base.step(m("2026-12-22 02:00", "night.gguf"))
	if model != "" || c.State != nightOn || c.Day != "" {
		t.Fatalf("%q %+v", model, c)
	}
	if c, model = c.step(m("2026-12-22 08:00", "night.gguf")); model != "" || c.State != nightBack {
		t.Fatalf("%q %+v", model, c)
	}

	// Refused: skipped for the night, and apps carry on as by day.
	c, _ = base.step(m("2026-12-22 01:00", "day.gguf"))
	c, _ = c.step(nightMoment{now: at(t, zone, "2026-12-22 01:01"), inUse: "day.gguf", job: store.JobFailed,
		jobResult: "not enough memory"})
	if c.State != nightSkipped || c.Why != "not enough memory" {
		t.Fatalf("%+v", c)
	}
	if v := c.view(at(t, zone, "2026-12-22 03:00"), "day.gguf"); v.State != "skipped" || v.Why != "not enough memory" {
		t.Fatalf("%+v", v)
	}

	// Someone chose another model in the night: it stays.
	c, _ = base.step(m("2026-12-22 01:00", "day.gguf"))
	c.State = nightOn
	if c, model = c.step(m("2026-12-22 03:00", "other.gguf")); model != "" || c.State != nightBack {
		t.Fatalf("%q %+v", model, c)
	}

	// Turned off in the night: back to the day's model at once.
	c, _ = base.step(m("2026-12-22 01:00", "day.gguf"))
	c.State = nightOn
	c.Model = ""
	if c, model = c.step(m("2026-12-22 03:00", "night.gguf")); model != "day.gguf" || c.State != nightBack {
		t.Fatalf("%q %+v", model, c)
	}

	// Still on from last night: tonight carries on with it.
	c, _ = base.step(m("2026-12-22 01:00", "day.gguf"))
	c.State = nightOn
	c, model = c.step(m("2026-12-23 01:30", "night.gguf"))
	if model != "" || c.State != nightOn || c.Night != "2026-12-23T01:00:00Z" || c.Day != "day.gguf" {
		t.Fatalf("%q %+v", model, c)
	}

	// The night ended before a quiet moment.
	c, _ = base.step(nightMoment{now: at(t, zone, "2026-12-22 06:59"), inUse: "day.gguf", answering: 1})
	if c, model = c.step(m("2026-12-22 07:00", "day.gguf")); model != "" || c.State != nightSkipped {
		t.Fatalf("%q %+v", model, c)
	}
}

func TestWorking(t *testing.T) {
	var wk working
	done := wk.add("llama-cpp", false)
	bg := wk.add("llama-cpp", true)
	if a, b := wk.now("llama-cpp"); a != 1 || b != 1 {
		t.Fatal(a, b)
	}
	done()
	bg()
	if a, b := wk.now("llama-cpp"); a != 0 || b != 0 {
		t.Fatal(a, b)
	}
}
