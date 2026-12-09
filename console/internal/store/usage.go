package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// AI use on the node (patai_docs notes/usage.md): a line for each request the gateway answers, and each day's totals by
// app, who, part, model and where it ran. Counts only, never what was asked or answered.

// APIRequest is a line of the gateway's log, and what it adds to a day's totals.
//
// The log names the key a request came with, or the app whose key it was, or the person for their own calls on 443.
// A person an app names for a call (X-Patai-For) is in the day's totals, not in the log: a line for each request would
// show when each person is up.
type APIRequest struct {
	ID           int64  `json:"id"`
	At           string `json:"at"`
	Day          string `json:"day"`
	App          string `json:"app"`
	AppTitle     string `json:"-"`
	KeyID        int64  `json:"key_id"`
	Key          string `json:"key"`
	Person       string `json:"person,omitempty"`
	Who          string `json:"-"` // whose use it is in the totals: WhoPerson+id, WhoKey+id or WhoApp
	WhoName      string `json:"-"`
	Part         string `json:"part"`
	Place        string `json:"where"` // PlaceNode, or the outside service's id
	API          string `json:"api"`
	Endpoint     string `json:"endpoint"`
	Model        string `json:"model"`
	Status       int    `json:"status"`
	InputTokens  int64  `json:"input_tokens"`  // all it read, those from a cache too
	CachedTokens int64  `json:"cached_tokens"` // of those, what came from a cache
	OutputTokens int64  `json:"output_tokens"`
	Images       int64  `json:"images"`
	Millis       int64  `json:"millis"`
	ModelMillis  int64  `json:"model_ms"` // what the node's model worked on it; 0 for an outside one
	CostMicros   int64  `json:"cost_micros"`
	Cost         string `json:"cost"` // CostNone, CostExact, CostEstimate or CostUnknown
	Chunks       int64  `json:"-"`    // a stream's events, as the gateway counts them
}

const (
	WhoPerson = "person:"
	WhoKey    = "key:"
	WhoApp    = "app"     // the app's own work, for nobody
	WhoGone   = "removed" // people who were removed, together

	PlaceNode = "node"

	CostNone     = "none"     // a model of the node's
	CostExact    = "exact"    // what the service said it charged
	CostEstimate = "estimate" // from the model's prices when it was asked
	CostUnknown  = "unknown"  // an outside model with no price known
)

// The log is kept for 30 days, and to this many lines, about 12 MB. Totals are kept 13 months, this one and the 12
// before it, to a number of rows, about 10 MB: a node with many people, apps and models keeps fewer days. UsageDays is
// the most days a question asks for, which 13 months always hold.
const (
	RequestDays  = 30
	requestsKeep = 60000
	UsageMonths  = 13
	UsageDays    = 366
	usageKeep    = 60000
)

// Day is the day a moment counts towards, in the node's time zone.
func Day(at time.Time, zone *time.Location) string { return at.In(zone).Format("2006-01-02") }

// PruneUse drops what's past keeping. The gateway runs it at start and every hour, so a node that's stopped using AI
// still forgets on time.
func (s *Store) PruneUse() error {
	zone, _ := s.Zone()
	return s.tx(func(tx *sql.Tx) error { return pruneUse(tx, zone, 0) })
}

// pruneUse drops what's past keeping, with room for adding more lines: the log's oldest past 30 days or its lines, and
// totals before this month 12 months ago, in the node's time zone, or past their rows, the oldest days first, whole.
func pruneUse(tx *sql.Tx, zone *time.Location, adding int) error {
	now := time.Now()
	if _, err := tx.Exec(`DELETE FROM ai_requests WHERE id <= (SELECT COALESCE(MAX(id), 0) FROM ai_requests) - ?`,
		requestsKeep-adding); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM ai_requests WHERE at < ?`, now.UTC().AddDate(0, 0, -RequestDays).Format(time.RFC3339)); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM ai_usage WHERE day < ?`, usageFrom(now, zone)); err != nil {
		return err
	}
	var rows int64
	if err := tx.QueryRow(`SELECT COUNT(*) FROM ai_usage`).Scan(&rows); err != nil {
		return err
	}
	for rows > usageKeep-int64(adding) {
		res, err := tx.Exec(`DELETE FROM ai_usage WHERE day = (SELECT MIN(day) FROM ai_usage)`)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			break
		}
		rows -= n
	}
	return nil
}

// usageFrom is the first day totals are kept for: the first of the month 12 months before this one.
func usageFrom(now time.Time, zone *time.Location) string {
	at := now.In(zone)
	return time.Date(at.Year(), at.Month()-(UsageMonths-1), 1, 0, 0, 0, 0, zone).Format("2006-01-02")
}

// AddAPIRequests records a batch of requests, oldest first, with the totals they add to, after dropping what's past
// keeping, in a transaction of its own: a store that's full can still make room. A line for someone removed since its
// request began, such as an answer still streaming, is written as removed people's, with no name or id, as removing
// them did to what was written before (forgetUse).
func (s *Store) AddAPIRequests(list []APIRequest) error {
	if len(list) == 0 {
		return nil
	}
	zone, _ := s.Zone()
	if err := s.tx(func(tx *sql.Tx) error { return pruneUse(tx, zone, len(list)) }); err != nil {
		return err
	}
	return s.tx(func(tx *sql.Tx) error {
		here := map[string]bool{}
		gone := func(uid string) (bool, error) {
			if known, ok := here[uid]; ok {
				return !known, nil
			}
			var n int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM people WHERE uid = ?`, uid).Scan(&n); err != nil {
				return false, err
			}
			here[uid] = n > 0
			return n == 0, nil
		}
		for _, r := range list {
			if r.Day == "" {
				r.Day = r.At[:min(len(r.At), 10)]
			}
			if uid, ok := strings.CutPrefix(r.Who, WhoPerson); ok {
				if g, err := gone(uid); err != nil {
					return err
				} else if g {
					r.Who, r.WhoName = WhoGone, ""
				}
			}
			if r.Person != "" {
				if g, err := gone(r.Person); err != nil {
					return err
				} else if g {
					r.Person, r.Key = "", ""
				}
			}
			if r.Cost == "" {
				r.Cost = CostNone
			}
			if _, err := tx.Exec(`INSERT INTO ai_requests (at, day, app, key_id, key_name, person, part, place, api, endpoint,
				model, status, input_tokens, cached_tokens, output_tokens, images, millis, model_ms, cost_micros, cost)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				r.At, r.Day, r.App, r.KeyID, r.Key, r.Person, r.Part, r.Place, r.API, r.Endpoint, r.Model, r.Status,
				r.InputTokens, r.CachedTokens, r.OutputTokens, r.Images, r.Millis, r.ModelMillis, r.CostMicros, r.Cost); err != nil {
				return err
			}
			// What isn't a model's work, such as a search or a file, is in the log only.
			if r.Model == "" {
				continue
			}
			failed, unknown := 0, 0
			if r.Status >= 400 {
				failed = 1
			}
			if r.Cost == CostUnknown {
				unknown = 1
			}
			if _, err := tx.Exec(`INSERT INTO ai_usage (day, app, app_title, who, who_name, part, model, place, requests,
				errors, input_tokens, cached_tokens, output_tokens, images, model_ms, cost_micros, cost_unknown)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (day, app, who, part, model, place) DO UPDATE SET app_title = excluded.app_title,
				who_name = excluded.who_name, requests = requests + 1, errors = errors + excluded.errors,
				input_tokens = input_tokens + excluded.input_tokens, cached_tokens = cached_tokens + excluded.cached_tokens,
				output_tokens = output_tokens + excluded.output_tokens, images = images + excluded.images,
				model_ms = model_ms + excluded.model_ms, cost_micros = cost_micros + excluded.cost_micros,
				cost_unknown = cost_unknown + excluded.cost_unknown`,
				r.Day, r.App, r.AppTitle, r.Who, r.WhoName, r.Part, r.Model, r.Place, failed, r.InputTokens, r.CachedTokens,
				r.OutputTokens, r.Images, r.ModelMillis, r.CostMicros, unknown); err != nil {
				return err
			}
		}
		return nil
	})
}

const requestColumns = `id, at, day, app, key_id, key_name, person, part, place, api, endpoint, model, status, input_tokens,
	cached_tokens, output_tokens, images, millis, model_ms, cost_micros, cost`

// APIRequests lists the log, newest first, before an id, and for one app if one is named.
func (s *Store) APIRequests(limit int, before int64, app string) ([]APIRequest, error) {
	if before <= 0 {
		before = 1 << 62
	}
	rows, err := s.db.Query(`SELECT `+requestColumns+` FROM ai_requests WHERE id < ? AND (? = '' OR app = ?)
		ORDER BY id DESC LIMIT ?`, before, app, app, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []APIRequest{}
	for rows.Next() {
		var r APIRequest
		if err := rows.Scan(&r.ID, &r.At, &r.Day, &r.App, &r.KeyID, &r.Key, &r.Person, &r.Part, &r.Place, &r.API,
			&r.Endpoint, &r.Model, &r.Status, &r.InputTokens, &r.CachedTokens, &r.OutputTokens, &r.Images, &r.Millis,
			&r.ModelMillis, &r.CostMicros, &r.Cost); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// UsageQuery asks for totals between two days, both included, grouped by any of day, app, who, part, model and where,
// for one app, who, model or place if named. Place "outside" is every outside service.
type UsageQuery struct {
	From, To string
	By       []string
	App      string
	Who      string
	Model    string
	Place    string
}

// UsageRow is a group's totals. The fields it isn't grouped by are empty.
type UsageRow struct {
	Day          string  `json:"day,omitempty"`
	Month        string  `json:"month,omitempty"` // YYYY-MM
	App          string  `json:"app,omitempty"`
	AppTitle     string  `json:"app_title,omitempty"`
	Who          string  `json:"who,omitempty"`
	WhoName      string  `json:"who_name,omitempty"`
	Part         *string `json:"part,omitempty"`
	Model        string  `json:"model,omitempty"`
	Place        string  `json:"where,omitempty"`
	Requests     int64   `json:"requests"`
	Errors       int64   `json:"errors"`
	InputTokens  int64   `json:"input_tokens"`
	CachedTokens int64   `json:"cached_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	Images       int64   `json:"images"`
	ModelMillis  int64   `json:"model_ms"`
	CostMicros   int64   `json:"-"`
	CostUSD      float64 `json:"cost_usd"`
	CostUnknown  int64   `json:"cost_unknown"`
}

// The columns a query can group by, as the API names them. A month is its days.
var usageGroups = map[string]string{"day": "day", "month": "substr(day, 1, 7)", "app": "app", "who": "who", "part": "part",
	"model": "model", "where": "place"}

// ErrBadQuery is a query grouping by something there isn't.
var ErrBadQuery = errors.New("usage can be grouped by day, month, app, who, part, model and where")

// Usage answers a query: a row for each group, busiest first, and the total.
func (s *Store) Usage(q UsageQuery) ([]UsageRow, UsageRow, error) {
	var groups []string
	for _, name := range q.By {
		column, ok := usageGroups[name]
		if !ok {
			return nil, UsageRow{}, ErrBadQuery
		}
		if !contains(groups, column) {
			groups = append(groups, column)
		}
	}
	where := []string{"day >= ?", "day <= ?"}
	args := []any{q.From, q.To}
	if q.App != "" {
		where, args = append(where, "app = ?"), append(args, q.App)
	}
	if q.Who != "" {
		where, args = append(where, "who = ?"), append(args, q.Who)
	}
	if q.Model != "" {
		where, args = append(where, "model = ?"), append(args, q.Model)
	}
	switch q.Place {
	case "":
	case "outside":
		where = append(where, "place != '"+PlaceNode+"'")
	default:
		where, args = append(where, "place = ?"), append(args, q.Place)
	}
	sums := `SUM(requests), SUM(errors), SUM(input_tokens), SUM(cached_tokens), SUM(output_tokens), SUM(images),
		SUM(model_ms), SUM(cost_micros), SUM(cost_unknown)`
	// A group's names are its latest.
	named := map[string]string{"app": "app_title", "who": "who_name"}
	selects := []string{}
	for _, g := range groups {
		selects = append(selects, g)
		if n, ok := named[g]; ok {
			selects = append(selects, fmt.Sprintf("(SELECT %s FROM ai_usage x WHERE x.%s = ai_usage.%s ORDER BY x.day DESC LIMIT 1)", n, g, g))
		}
	}
	query := `SELECT ` + strings.Join(append(selects, sums), ", ") + ` FROM ai_usage WHERE ` + strings.Join(where, " AND ")
	if len(groups) > 0 {
		query += ` GROUP BY ` + strings.Join(groups, ", ") + ` ORDER BY SUM(input_tokens + output_tokens) DESC, SUM(requests) DESC`
	}
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, UsageRow{}, err
	}
	defer rows.Close()
	list := []UsageRow{}
	var total UsageRow
	for rows.Next() {
		var u UsageRow
		var part string
		dest := []any{}
		for _, g := range groups {
			switch g {
			case "day":
				dest = append(dest, &u.Day)
			case usageGroups["month"]:
				dest = append(dest, &u.Month)
			case "app":
				dest = append(dest, &u.App, &u.AppTitle)
			case "who":
				dest = append(dest, &u.Who, &u.WhoName)
			case "part":
				dest = append(dest, &part)
			case "model":
				dest = append(dest, &u.Model)
			case "place":
				dest = append(dest, &u.Place)
			}
		}
		var n [9]sql.NullInt64
		for i := range n {
			dest = append(dest, &n[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, UsageRow{}, err
		}
		if contains(groups, "part") {
			u.Part = &part
		}
		u.Requests, u.Errors, u.InputTokens, u.CachedTokens, u.OutputTokens = n[0].Int64, n[1].Int64, n[2].Int64, n[3].Int64, n[4].Int64
		u.Images, u.ModelMillis, u.CostMicros, u.CostUnknown = n[5].Int64, n[6].Int64, n[7].Int64, n[8].Int64
		u.CostUSD = dollars(u.CostMicros)
		if u.Requests == 0 && len(groups) == 0 {
			continue
		}
		total.add(u)
		list = append(list, u)
	}
	if len(groups) == 0 {
		return []UsageRow{}, total, rows.Err()
	}
	return list, total, rows.Err()
}

func (u *UsageRow) add(o UsageRow) {
	u.Requests += o.Requests
	u.Errors += o.Errors
	u.InputTokens += o.InputTokens
	u.CachedTokens += o.CachedTokens
	u.OutputTokens += o.OutputTokens
	u.Images += o.Images
	u.ModelMillis += o.ModelMillis
	u.CostMicros += o.CostMicros
	u.CostUnknown += o.CostUnknown
	u.CostUSD = dollars(u.CostMicros)
}

// dollars is micro-dollars as dollars, to the hundredth of a cent.
func dollars(micros int64) float64 { return math.Round(float64(micros)/100) / 1e4 }

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// UsedOn is what a key has used on a day, in tokens and images, for its limits.
func (s *Store) UsedOn(day string, keyID int64) (tokens, images int64, err error) {
	err = s.db.QueryRow(`SELECT COALESCE(SUM(input_tokens + output_tokens), 0), COALESCE(SUM(images), 0)
		FROM ai_usage WHERE day = ? AND who = ?`, day, fmt.Sprintf("%s%d", WhoKey, keyID)).Scan(&tokens, &images)
	return tokens, images, err
}

// PartsOn is the parts an app has named on a day, which it may name 16 of.
func (s *Store) PartsOn(day, app string) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT part FROM ai_usage WHERE day = ? AND app = ?`, day, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []string{}
	for rows.Next() {
		var part string
		if err := rows.Scan(&part); err != nil {
			return nil, err
		}
		list = append(list, part)
	}
	return list, rows.Err()
}

// forgetUse is what removing a person does to their use: their totals join "removed" for each day, app, part, model
// and place, so the node's still add up and none names them, and their own calls in the log lose their name.
func forgetUse(tx *sql.Tx, uid string) error {
	who := WhoPerson + uid
	if _, err := tx.Exec(`INSERT INTO ai_usage (day, app, app_title, who, who_name, part, model, place, requests, errors,
		input_tokens, cached_tokens, output_tokens, images, model_ms, cost_micros, cost_unknown)
		SELECT day, app, app_title, ?, '', part, model, place, requests, errors, input_tokens, cached_tokens, output_tokens,
		images, model_ms, cost_micros, cost_unknown FROM ai_usage WHERE who = ?
		ON CONFLICT (day, app, who, part, model, place) DO UPDATE SET requests = requests + excluded.requests,
		errors = errors + excluded.errors, input_tokens = input_tokens + excluded.input_tokens,
		cached_tokens = cached_tokens + excluded.cached_tokens, output_tokens = output_tokens + excluded.output_tokens,
		images = images + excluded.images, model_ms = model_ms + excluded.model_ms,
		cost_micros = cost_micros + excluded.cost_micros, cost_unknown = cost_unknown + excluded.cost_unknown`,
		WhoGone, who); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM ai_usage WHERE who = ?`, who); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE ai_requests SET person = '', key_name = '' WHERE person = ?`, uid)
	return err
}

// Zone is the node's time zone, which its days turn at: UTC until an owner sets one.
func (s *Store) Zone() (*time.Location, string) {
	name, err := s.Meta("zone")
	if err != nil || name == "" {
		return time.UTC, "UTC"
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC, "UTC"
	}
	return loc, name
}

// ErrBadZone is a time zone that isn't one of the IANA database's.
var ErrBadZone = errors.New("that isn't a time zone")

// SetZone sets the node's time zone.
func (s *Store) SetZone(name string, a Audit) (*time.Location, error) {
	if name == "" || name == "Local" {
		return nil, ErrBadZone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, ErrBadZone
	}
	return loc, s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO meta (key, value) VALUES ('zone', ?) ON CONFLICT (key) DO UPDATE SET
			value = excluded.value`, loc.String()); err != nil {
			return err
		}
		return addAudit(tx, a)
	})
}
