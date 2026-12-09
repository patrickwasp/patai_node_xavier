package api

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// AI use by app and by person (patai_docs notes/usage.md). The gateway counts every model call on the node: the app is
// the key's, so it's exact; the person is the session's on 443, and on the gateway for apps the one the app names, as
// long as they have the app; the day is the node's, in its time zone. Counts only, never what was asked or answered.

// forHeader names the person an app's call is for, by the node's id for them, the `sub` of the assertion the app got.
// Only the gateway for apps takes it, only for someone who has the app, and no service sees it.
const forHeader = "X-Patai-For"

// partHeader is a short label for the part of an app a call is from, such as Chat's answer, patbot or worker.
const partHeader = "X-Patai-Part"

var partName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)

// loc is the node's time zone, which its days turn at.
func (s *Server) loc() *time.Location {
	if zone := s.zone.Load(); zone != nil {
		return zone
	}
	zone, _ := s.Store.Zone()
	s.zone.Store(zone)
	return zone
}

// record is a request's line in the log as it starts: when, which day, which app, whose, and which part.
func (s *Server) record(r *http.Request, key keyRef, start time.Time) *store.APIRequest {
	day := store.Day(start, s.loc())
	return &store.APIRequest{At: start.UTC().Format(time.RFC3339Nano), Day: day, App: key.app, AppTitle: key.appTitle,
		KeyID: key.id, Key: key.name, Person: key.person, Who: key.who, WhoName: key.whoName,
		Part: s.book.part(s.Store, day, key.app, r.Header.Get(partHeader))}
}

// forPerson is an app's key with the person it names for a call, if they have the app; otherwise the app's own.
func (s *Server) forPerson(r *http.Request, key keyRef) keyRef {
	id := r.Header.Get(forHeader)
	if id == "" {
		return key
	}
	p, err := s.Store.PersonByUID(id)
	if err != nil || !p.Has(key.app) {
		return key
	}
	key.who, key.whoName = store.WhoPerson+p.UID, p.Name
	return key
}

// kept is a route whose requests store or fetch files, or a code interpreter's containers, rather than ask a model.
func kept(endpoint string) bool {
	return strings.HasPrefix(endpoint, "/v1/files") || strings.HasPrefix(endpoint, "/v1/containers")
}

// priced gives an outside model's answer its cost: what the service said it charged, or, from the model's prices when
// it was chosen, what it would have, with input read from its cache at the cache's price where that's known. With no
// price it's unknown, never nothing.
func priced(rec *store.APIRequest, m outsideModel) {
	if rec.Cost == store.CostExact {
		return
	}
	if m.PriceIn == nil || m.PriceOut == nil {
		rec.Cost = store.CostUnknown
		return
	}
	cachedPrice := *m.PriceIn
	if m.PriceCached != nil {
		cachedPrice = *m.PriceCached
	}
	// A price is dollars a million tokens, so a token at it is that many micro-dollars.
	micros := float64(rec.InputTokens-rec.CachedTokens)**m.PriceIn + float64(rec.CachedTokens)*cachedPrice +
		float64(rec.OutputTokens)**m.PriceOut
	rec.CostMicros, rec.Cost = int64(math.Round(micros)), store.CostEstimate
}

// whoView is whose use a row is: a person, a key, the app's own work, or people who were removed.
type whoView struct {
	Kind    string `json:"kind"`
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	MadeBy  string `json:"made_by,omitempty"` // a key's
	Deleted bool   `json:"deleted,omitempty"` // a key that's gone
	Ref     string `json:"ref"`               // what a query's who= takes for it
}

// usageRow is a group's totals as the API answers them: who named as they are now, and an outside service's and its
// model's names and prices, when the row is one.
type usageRow struct {
	store.UsageRow
	Who       *whoView `json:"who,omitempty"`
	WhoName   string   `json:"who_name,omitempty"`
	WhereName string   `json:"where_name,omitempty"`
	ModelName string   `json:"model_name,omitempty"`
	PriceIn   *float64 `json:"price_in,omitempty"`
	PriceOut  *float64 `json:"price_out,omitempty"`
}

type usageAnswer struct {
	Zone  string     `json:"zone"`
	From  string     `json:"from"`
	To    string     `json:"to"`
	Rows  []usageRow `json:"rows"`
	Total usageRow   `json:"total"`
	// Whether an owner has added an outside service, so a page can offer local and outside use apart.
	Outside bool `json:"outside"`
}

// usageQuery reads a query's days and groups: from and to, or the last days or whole months, today by default; by, app,
// who, model and where.
func (s *Server) usageQuery(r *http.Request) (store.UsageQuery, error) {
	q := r.URL.Query()
	today := store.Day(time.Now(), s.loc())
	out := store.UsageQuery{From: q.Get("from"), To: q.Get("to"), App: q.Get("app"), Who: q.Get("who"), Model: q.Get("model"),
		Place: q.Get("where")}
	if m := q.Get("months"); out.From == "" && m != "" {
		// Whole months, this one so far and the ones before it.
		n, err := strconv.Atoi(m)
		if err != nil || n < 1 || n > store.UsageMonths {
			return out, fmt.Errorf("months is 1 to %d", store.UsageMonths)
		}
		at, _ := time.ParseInLocation("2006-01-02", today, s.loc())
		out.From = time.Date(at.Year(), at.Month()-time.Month(n-1), 1, 0, 0, 0, 0, s.loc()).Format("2006-01-02")
	}
	if out.From == "" {
		days := 1
		if d := q.Get("days"); d != "" {
			n, err := strconv.Atoi(d)
			if err != nil || n < 1 || n > store.UsageDays {
				return out, fmt.Errorf("days is 1 to %d", store.UsageDays)
			}
			days = n
		}
		at, _ := time.ParseInLocation("2006-01-02", today, s.loc())
		out.From = at.AddDate(0, 0, 1-days).Format("2006-01-02")
	}
	if out.To == "" {
		out.To = today
	}
	for _, day := range []string{out.From, out.To} {
		if _, err := time.Parse("2006-01-02", day); err != nil {
			return out, errors.New("days are YYYY-MM-DD")
		}
	}
	if by := q.Get("by"); by != "" {
		out.By = strings.Split(by, ",")
	}
	return out, nil
}

// answerUsage runs a query and names each row's people and keys as they are now.
func (s *Server) answerUsage(w http.ResponseWriter, q store.UsageQuery) {
	rows, total, err := s.Store.Usage(q)
	if errors.Is(err, store.ErrBadQuery) {
		fail(w, http.StatusBadRequest, "bad-query", err.Error())
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	names, err := s.whoNames()
	if err != nil {
		s.failStore(w, err)
		return
	}
	_, zone := s.Store.Zone()
	cfg, local := s.outsideNow(), s.localModels()
	out := usageAnswer{Zone: zone, From: q.From, To: q.To, Rows: []usageRow{}, Total: usageRow{UsageRow: total},
		Outside: len(cfg.Providers) > 0}
	for _, row := range rows {
		view := usageRow{UsageRow: row}
		if row.Who != "" {
			view.Who = names.of(row.Who, row.WhoName)
			view.Who.Ref = row.Who
		}
		view.named(cfg, local)
		out.Rows = append(out.Rows, view)
	}
	writeJSON(w, http.StatusOK, out)
}

// localModels is each model the node's services can run, by the name it answers as, and what it's called.
func (s *Server) localModels() map[string]string {
	out := map[string]string{}
	for _, service := range workloads.ServiceNames(s.RecipesPath) {
		if m, err := workloads.ReadManifest(s.RecipesPath, service); err == nil {
			for _, pin := range m.Models {
				if pin.Title != "" {
					out[pin.Name] = pin.Title
				}
			}
		}
	}
	return out
}

// named names a row's model as its recipe does, for a local one, or an outside service and model as the owner set
// them, with the model's price.
func (v *usageRow) named(cfg outsideConfig, local map[string]string) {
	if title, ok := local[v.Model]; ok && (v.Place == "" || v.Place == store.PlaceNode) {
		v.ModelName = title
	}
	if v.Place == store.PlaceNode {
		return
	}
	if v.Model != "" {
		if p, m, ok := cfg.find(v.Model); ok && (v.Place == "" || v.Place == p.ID) {
			v.ModelName, v.PriceIn, v.PriceOut = m.Name, m.PriceIn, m.PriceOut
		}
	}
	for _, p := range cfg.Providers {
		if v.Place != "" && p.ID == v.Place {
			v.WhereName = p.Title
		}
	}
}

// names is who people and keys are now: a row keeps the name they had, for one that's gone.
type names struct {
	people map[string]string
	keys   map[string]store.Key
}

func (s *Server) whoNames() (names, error) {
	n := names{people: map[string]string{}, keys: map[string]store.Key{}}
	people, err := s.Store.People()
	if err != nil {
		return n, err
	}
	for _, p := range people {
		n.people[p.UID] = p.Name
	}
	keys, err := s.Store.Keys()
	if err != nil {
		return n, err
	}
	for _, k := range keys {
		n.keys[strconv.FormatInt(k.ID, 10)] = k
	}
	return n, nil
}

func (n names) of(who, kept string) *whoView {
	switch {
	case strings.HasPrefix(who, store.WhoPerson):
		id := strings.TrimPrefix(who, store.WhoPerson)
		if name, ok := n.people[id]; ok {
			return &whoView{Kind: "person", ID: id, Name: name}
		}
		return &whoView{Kind: "removed", Name: "Removed people"}
	case strings.HasPrefix(who, store.WhoKey):
		id := strings.TrimPrefix(who, store.WhoKey)
		if k, ok := n.keys[id]; ok {
			return &whoView{Kind: "key", ID: id, Name: k.Name, MadeBy: k.CreatedBy}
		}
		return &whoView{Kind: "key", ID: id, Name: kept, Deleted: true}
	case who == store.WhoGone:
		return &whoView{Kind: "removed", Name: "Removed people"}
	}
	return &whoView{Kind: "app", Name: kept}
}

// usage is AI use on the node, for owners: by any of day, app, who, part, model and where, over up to 400 days.
func (s *Server) usage(w http.ResponseWriter, r *http.Request, p *Principal) {
	q, err := s.usageQuery(r)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad-query", err.Error())
		return
	}
	s.answerUsage(w, q)
}

// ownUsage is a person's own AI use, for their Account page, grouped as they ask, by app and model at most.
func (s *Server) ownUsage(w http.ResponseWriter, r *http.Request, p *Principal) {
	q, err := s.usageQuery(r)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad-query", err.Error())
		return
	}
	for _, by := range q.By {
		if by == "who" {
			fail(w, http.StatusBadRequest, "bad-query", "this is your own use")
			return
		}
	}
	q.Who = store.WhoPerson + p.UID
	s.answerUsage(w, q)
}

// zoneOf answers the node's time zone.
func (s *Server) zoneOf(w http.ResponseWriter, r *http.Request, p *Principal) {
	_, zone := s.Store.Zone()
	writeJSON(w, http.StatusOK, map[string]string{"zone": zone})
}

// setZone sets the node's time zone, which its days turn at: usage's, keys' daily limits, Today.
func (s *Server) setZone(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		Zone string `json:"zone"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	zone, err := s.Store.SetZone(body.Zone, s.audit(r, p.Actor(), "zone", body.Zone, "ok"))
	if errors.Is(err, store.ErrBadZone) {
		fail(w, http.StatusBadRequest, "bad-zone", err.Error())
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.zone.Store(zone)
	writeJSON(w, http.StatusOK, map[string]string{"zone": zone.String()})
}
