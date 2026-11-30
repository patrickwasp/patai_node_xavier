package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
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
