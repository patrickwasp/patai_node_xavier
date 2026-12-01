package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"patai/console/internal/store"
)

// The audit trail (patai_docs notes/people.md, 10): what owners change on the node and every account event, for owners
// on the Logs page and for their programs and agents with an audit token. Newest first, narrowed by kind, action,
// person, result, address and time, and paged by sequence.
func auditFilter(r *http.Request) store.AuditFilter {
	q := r.URL.Query()
	f := store.AuditFilter{Kind: q.Get("kind"), Action: q.Get("action"), Person: q.Get("person"), Result: q.Get("result"),
		Source: q.Get("address"), Since: q.Get("since")}
	f.Before, _ = strconv.ParseInt(q.Get("before"), 10, 64)
	f.After, _ = strconv.ParseInt(q.Get("after"), 10, 64)
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	return f
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request, p *Principal) {
	list, err := s.Store.Audits(auditFilter(r))
	if err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// followAudit sends entries as they're written, as server-sent events, from after the sequence given or the newest. An
// agent watching for refused sign-ins follows with kind=account&result=wrong%20password, say.
func (s *Server) followAudit(w http.ResponseWriter, r *http.Request, p *Principal) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, http.StatusInternalServerError, "internal", "can't stream")
		return
	}
	f := auditFilter(r)
	if f.After <= 0 {
		latest, err := s.Store.Audits(store.AuditFilter{Limit: 1})
		if err != nil {
			s.failStore(w, err)
			return
		}
		if len(latest) > 0 {
			f.After = latest[0].Seq
		}
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	quiet := 0
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
		f.Limit = 200
		list, err := s.Store.Audits(f)
		if err != nil {
			return
		}
		for _, a := range list {
			fmt.Fprintf(w, "id: %d\nevent: entry\ndata: %s\n\n", a.Seq, jsonLine(a))
			f.After = a.Seq
		}
		if len(list) > 0 {
			quiet = 0
			flusher.Flush()
			continue
		}
		if quiet++; quiet >= 15 {
			quiet = 0
			fmt.Fprint(w, ": still here\n\n")
			flusher.Flush()
		}
	}
}

func jsonLine(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// keyUses is which keys and tokens the trail has seen from which addresses today: it notes each one's first use a day from
// each address, so a key used from somewhere new shows, and the trail doesn't fill with every request.
type keyUses struct {
	mu   sync.Mutex
	day  string
	seen map[string]bool
}

func (s *Server) noteKeyUse(r *http.Request, t store.Token) {
	day := time.Now().UTC().Format("2006-01-02")
	address := addressOf(r)
	key := strconv.FormatInt(t.ID, 10) + "\x00" + address
	s.keyUses.mu.Lock()
	if s.keyUses.day != day || s.keyUses.seen == nil {
		s.keyUses.day, s.keyUses.seen = day, map[string]bool{}
	}
	if s.keyUses.seen[key] {
		s.keyUses.mu.Unlock()
		return
	}
	s.keyUses.seen[key] = true
	s.keyUses.mu.Unlock()
	a := s.accountEntry(r)
	a.Actor, a.Action, a.Target, a.Result = "token:"+t.Name, "key-use", t.Scope, "ok"
	s.Store.AddAudit(a)
}
