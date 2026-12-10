package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"patai/console/internal/events"
	"patai/console/internal/store"
)

// The console's live updates (GET /api/events): server-sent events that say what changed, so an open page asks again
// for what it shows instead of polling it. An event says only which answer is new ({"v":n}) or, for a job, the job, so
// nothing travels here that the person couldn't GET. Each topic is the GETs a page asks again (web/src/lib/state):
//
//	updates   /api/v1/updates          apps      /api/v1/workloads/status, /_patai/api/me
//	network   /api/v1/network          power     /api/v1/power-mode
//	clock     /api/v1/clock            disk      /api/v1/disk
//	status    /api/v1/status           job       a job, as GET /api/v1/jobs/{id} gives it
//	backup-disks, ssh-keys, logs: their pages' GETs
const (
	heartbeat = 20 * time.Second
	// How often the report's file is looked at while someone's watching. patai-report writes it once a minute.
	reportEvery = 5 * time.Second
)

// topicOf is the topic a rootd read's answer is shown under.
var topicOf = map[string]string{
	"update-status":   "updates",
	"workload-status": "apps",
	"apps-shown":      "apps",
	"network-status":  "network",
	"power-status":    "power",
	"clock-status":    "clock",
	"disk-status":     "disk",
	"backup-disks":    "backup-disks",
	"ssh-keys-list":   "ssh-keys",
	"log-boots":       "logs",
}

// Events is where changes are told; the server makes one if the config has none.
func (s *Server) broker() *events.Broker { return s.Events }

// RootdChanged is rootd.Kept's word that a read's answer is new.
func (s *Server) RootdChanged(verb string) {
	if topic, ok := topicOf[verb]; ok {
		s.broker().Publish(topic, nil)
	}
}

// JobChanged tells pages watching a job its new state.
func (s *Server) JobChanged(id int64) {
	if s.Store == nil {
		return
	}
	if j, err := s.Store.Job(id); err == nil {
		s.broker().Publish("job", j)
	}
}

// Watched says whether anyone has the console open, so the slow reads are kept fresh only then.
func (s *Server) Watched() bool { return s.watch.Watched() }

// WatchReport tells pages when patai-report writes a new report, while anyone's watching.
func (s *Server) WatchReport(ctx context.Context) {
	var last time.Time
	t := time.NewTicker(reportEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !s.Watched() {
			continue
		}
		info, err := os.Stat(s.ReportPath)
		if err != nil || info.ModTime().Equal(last) {
			continue
		}
		if !last.IsZero() {
			s.broker().Publish("status", nil)
		}
		last = info.ModTime()
	}
}

// memberTopics are what a person who isn't an owner hears: whether their apps are on.
var memberTopics = map[string]bool{"apps": true}

func topicsFor(p *Principal) func(string) bool {
	if p.has("viewer") {
		return nil
	}
	return func(topic string) bool { return memberTopics[topic] }
}

// streams are the open event streams, by whom they're for: a person, or a token. A change to who that is, a role
// changed or a token deleted, closes theirs at once; a session that ends closes its own through signins.hold.
type streams struct {
	mu   sync.Mutex
	next uint64
	open map[string]map[uint64]context.CancelFunc
}

// add is a stream for these, until the returned func is called; its context ends when closeFor names one of them.
func (st *streams) add(ctx context.Context, keys ...string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	st.mu.Lock()
	if st.open == nil {
		st.open = map[string]map[uint64]context.CancelFunc{}
	}
	st.next++
	id := st.next
	for _, key := range keys {
		if st.open[key] == nil {
			st.open[key] = map[uint64]context.CancelFunc{}
		}
		st.open[key][id] = cancel
	}
	st.mu.Unlock()
	return ctx, func() {
		st.mu.Lock()
		for _, key := range keys {
			delete(st.open[key], id)
			if len(st.open[key]) == 0 {
				delete(st.open, key)
			}
		}
		st.mu.Unlock()
		cancel()
	}
}

// closeFor ends every stream for key at once.
func (st *streams) closeFor(key string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, cancel := range st.open[key] {
		cancel()
	}
}

func personStreams(uid string) string { return "person:" + uid }
func tokenStreams(id int64) string    { return "token:" + strconv.FormatInt(id, 10) }

// sameCaller says whether a request's caller is still who its stream was opened for: the same session or token, with
// the same role, and nothing to do first that the API would stop them for (a password to choose, two-step sign-in to
// set up). A role changed, a session ended or revoked, a token deleted or run out: not the same.
func (s *Server) sameCaller(r *http.Request, p *Principal) bool {
	now := s.principal(r)
	return now != nil && now.Kind == p.Kind && now.Session == p.Session && now.TokenID == p.TokenID && now.Role == p.Role &&
		!now.MustChange && !now.TwoStepSetup
}

// followEvents is GET /api/events. It ends when the browser goes; when the session it came with ends, is revoked or
// signs out, or its person's role changes, at once (signins.hold, streams); and when a check before each event or
// heartbeat finds the caller isn't who the stream was opened for. A signed-out stream hears so first; one whose role
// changed is just closed, and the page opens another with the topics its role has now.
func (s *Server) followEvents(w http.ResponseWriter, r *http.Request, p *Principal) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, http.StatusInternalServerError, "internal", "events can't be sent here")
		return
	}
	ctx := r.Context()
	var keys []string
	if p.Kind == "session" {
		var release func()
		ctx, release = s.signins.hold(ctx, p.Session, "events")
		defer release()
		keys = append(keys, personStreams(p.UID))
	} else {
		keys = append(keys, tokenStreams(p.TokenID))
	}
	ctx, closed := s.streams.add(ctx, keys...)
	defer closed()

	wants := topicsFor(p)
	ch, stop := s.broker().Follow(wants)
	defer stop()
	defer s.watch.Follow()()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	hello, _ := json.Marshal(map[string]any{"versions": s.broker().Versions(wants)})
	fmt.Fprintf(w, "retry: 3000\nevent: hello\ndata: %s\n\n", hello)
	flusher.Flush()

	// end tells a signed-out page so, once, and stops; one whose role changed is just closed.
	end := func() {
		if r.Context().Err() != nil {
			return
		}
		if now := s.principal(r); now == nil || now.Session != p.Session || now.TokenID != p.TokenID {
			fmt.Fprint(w, "event: session\ndata: {\"signed_out\":true}\n\n")
			flusher.Flush()
		}
	}
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			end()
			return
		case e, open := <-ch:
			if !open {
				// Dropped for falling behind: the page reconnects and asks again.
				return
			}
			if !s.sameCaller(r, p) {
				end()
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Topic, e.Data)
			flusher.Flush()
		case <-beat.C:
			if !s.sameCaller(r, p) {
				end()
				return
			}
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

// jobQueued tells pages of a job just made.
func (s *Server) jobQueued(j store.Job) {
	s.broker().Publish("job", j)
}
