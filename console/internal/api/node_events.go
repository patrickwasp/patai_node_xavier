package api

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"patai/console/internal/store"
	"patai/console/internal/updates"
)

// What's wrong with the node itself, told to the apps on their people events as `node` (people_gateway.go), so Chat can
// notify its owners away from it: an update that wasn't installed or went back, a backup that wasn't made, a disk
// nearly full. Each is told once: an update for its release, a backup until one is made, a disk until there's room
// again. What's told is kept, and only once an app was listening, so one found while Chat was starting, as after a
// release that went back, is told when it's there.

// trouble is a problem as it is now: `which` names this one of it, or is empty when there's none.
type trouble struct {
	which string
	event personEvent
}

const (
	// As the console's pages count a disk (web/src/lib/health.ts): full enough to say, and with room again.
	diskFull = 0.95
	diskRoom = 0.85
	// How often they're looked at, as patai-report writes its report.
	troubleEvery = time.Minute
)

// WatchTrouble tells the apps of each problem as it comes.
func (s *Server) WatchTrouble(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(troubleEvery):
		}
		s.tellTrouble()
	}
}

func (s *Server) tellTrouble() {
	for problem, look := range map[string]func() *trouble{
		"update": s.updateTrouble, "backup": s.backupTrouble, "disk": s.diskTrouble,
	} {
		now := look()
		if now == nil {
			continue
		}
		key := "told_" + problem
		told, err := s.Store.Meta(key)
		if err == nil && told != now.which {
			if now.which != "" {
				now.event.Type, now.event.Problem = "node", problem
				if s.feed.send(now.event) == 0 {
					continue
				}
			}
			err = s.Store.SetMeta(key, now.which)
		}
		if err != nil {
			log.Printf("the node's problems: %v", err)
		}
	}
}

// troubleReport is what this reads of patai-report's.
type troubleReport struct {
	Disks     map[string]any `json:"disks"`
	Rollbacks []struct {
		Version string `json:"version"`
		// The install it undid, by its time in the history.
		Installed string `json:"installed"`
	} `json:"rollbacks"`
}

func (s *Server) troubleReport() (troubleReport, bool) {
	var report troubleReport
	data, err := os.ReadFile(s.ReportPath)
	return report, err == nil && json.Unmarshal(data, &report) == nil
}

// updateTrouble is the last install, if it failed, or the release it installed, if the node went back from it. Nil while
// one is running, or if there's never been one.
func (s *Server) updateTrouble() *trouble {
	data, err := os.ReadFile(filepath.Join(s.ResultsDir, "update-history.json"))
	var history []updates.Install
	if err != nil || json.Unmarshal(data, &history) != nil || len(history) == 0 || history[0].State == "running" {
		return nil
	}
	last := history[0]
	if last.State == "failed" {
		return &trouble{which: last.Version, event: personEvent{Version: last.Version}}
	}
	if report, ok := s.troubleReport(); ok && last.Version != s.Release {
		for _, back := range report.Rollbacks {
			// Told of each install that went back; one that keeps failing, once.
			if back.Version == last.Version && back.Installed == last.Time {
				return &trouble{which: last.Version + " " + last.Time, event: personEvent{Version: last.Version}}
			}
		}
	}
	return &trouble{}
}

// backupTrouble is the last backup to end, if it failed. Nil if there's never been one.
func (s *Server) backupTrouble() *trouble {
	jobs, err := s.Store.Jobs(50)
	if err != nil {
		return nil
	}
	for _, j := range jobs {
		if j.Kind != jobBackup {
			continue
		}
		switch j.State {
		case store.JobFailed:
			return &trouble{which: "failed"}
		case store.JobSucceeded:
			return &trouble{}
		}
	}
	return nil
}

// diskTrouble is the fullest disk, if it's nearly full. Nil between that and having room again, so one that goes back
// and forth is told once.
func (s *Server) diskTrouble() *trouble {
	report, ok := s.troubleReport()
	if !ok {
		return nil
	}
	fullest := -1.0
	for _, name := range []string{"root", "persist", "data"} {
		disk, _ := report.Disks[name].(map[string]any)
		size, _ := disk["size"].(float64)
		used, _ := disk["used"].(float64)
		if size > 0 {
			fullest = max(fullest, used/size)
		}
	}
	switch {
	case fullest >= diskFull:
		return &trouble{which: "full", event: personEvent{Percent: min(int(fullest*100), 100)}}
	case fullest >= 0 && fullest < diskRoom:
		return &trouble{}
	}
	return nil
}
