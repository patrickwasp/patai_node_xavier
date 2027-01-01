package api

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"patai/console/internal/store"
)

// Apps hear of each of the node's problems once: an update for its release, whether it failed or went back, a backup
// until one is made, a disk until there's room again; and one from before an app was listening, once it is.
func TestAppsHearTheNodesTrouble(t *testing.T) {
	r := newRig(t)
	r.s.ResultsDir = t.TempDir()
	installed, undone := "t1", "t1"
	history := func(version, state string) {
		os.WriteFile(filepath.Join(r.s.ResultsDir, "update-history.json"),
			fmt.Appendf(nil, `[{"version": %q, "state": %q, "time": %q, "source": "automatic"}]`, version, state, installed), 0o644)
	}
	report := func(used int, back string) {
		os.WriteFile(r.s.ReportPath, fmt.Appendf(nil, `{"disks": {"root": {"size": 100, "used": 40}, "persist": null,
			"data": {"size": 100, "used": %d}, "nvme_present": true}, "rollbacks": [{"version": %q, "installed": %q}]}`, used, back, undone), 0o644)
	}
	backup := func(state string) {
		j, _, err := r.s.Store.CreateJob(store.Job{Kind: jobBackup, Actor: "schedule", BootID: "boot-1"}, store.NewUID(),
			store.Audit{Actor: "schedule", Action: jobBackup, Result: "queued"})
		if err == nil {
			err = r.s.Store.SetJob(j.ID, state, "", "boot-1")
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// Nothing known, then a failed update that no app is there to hear of.
	r.s.tellTrouble()
	history("2", "failed")
	r.s.tellTrouble()

	events, done := r.s.feed.subscribe("chat")
	defer done()
	expect := func(what string, want ...string) {
		t.Helper()
		r.s.tellTrouble()
		r.s.tellTrouble()
		got := []string{}
		for len(events) > 0 {
			e := <-events
			got = append(got, fmt.Sprint(e.Type, e.ID, " ", e.Problem, " ", e.Version, e.Percent))
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Fatalf("%s: %q, not %q", what, got, want)
		}
	}
	expect("once an app listens", "node update 20")
	history("2", "running")
	expect("tried again")
	history("2", "failed")
	expect("and failed again")
	history("3", "ok")
	expect("installed")
	report(96, "3")
	expect("went back, and the disk full", "node disk 96", "node update 30")
	report(90, "3")
	expect("a little room")
	report(97, "3")
	expect("full again")
	report(50, "3")
	expect("room")
	report(95, "3")
	expect("full anew", "node disk 95")
	// The same release again: what it went back from before isn't this install.
	installed = "t2"
	history("3", "ok")
	expect("installed again")
	undone = "t2"
	report(95, "3")
	expect("and went back again", "node update 30")
	installed, undone = "t3", "t3"
	history("3", "ok")
	report(95, "3")
	expect("and once more before this looked", "node update 30")
	backup(store.JobFailed)
	expect("a backup failed", "node backup 0")
	backup(store.JobFailed)
	expect("and the next")
	backup(store.JobSucceeded)
	expect("one made")
	backup(store.JobFailed)
	expect("failed anew", "node backup 0")
}
