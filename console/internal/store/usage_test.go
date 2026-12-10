package store

import (
	"fmt"
	"testing"
	"time"
)

// use is a request for the totals: a person's through an app, an app's own, or a key's.
func use(day, app, who, part, model, place string, in, out int64) APIRequest {
	return APIRequest{At: day + "T12:00:00Z", Day: day, App: app, AppTitle: app + " title", Who: who, WhoName: who,
		Part: part, Model: model, Place: place, Status: 200, InputTokens: in, OutputTokens: out}
}

func TestUsageGroupsByAppWhoModelAndDay(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Use is people's who are here: a line for someone who isn't is removed people's.
	s.Claim("ada", "hash", nil, Audit{})
	ada, _ := s.PersonByUsername("ada")
	ben, _ := s.AddPerson(NewPerson{Username: "ben", Name: "Ben", Role: RoleMember, Apps: []string{"chat"}}, "hash", Audit{})
	adaWho, benWho := WhoPerson+ada.UID, WhoPerson+ben.UID
	d1, d2 := "2026-12-07", "2026-12-08"
	outside := use(d2, "chat", adaWho, "answer", "openrouter/x", "openrouter", 1000, 100)
	outside.CachedTokens, outside.CostMicros, outside.Cost = 400, 2500, CostEstimate
	unpriced := use(d2, "chat", adaWho, "answer", "lan/m1", "lan", 10, 5)
	unpriced.Cost = CostUnknown
	search := use(d2, "chat", adaWho, "answer", "", PlaceNode, 0, 0) // a search: the log only
	if err := s.AddAPIRequests([]APIRequest{
		use(d1, "chat", adaWho, "answer", "gemma", PlaceNode, 100, 10),
		use(d2, "chat", adaWho, "answer", "gemma", PlaceNode, 200, 20),
		use(d2, "chat", adaWho, "patbot", "gemma", PlaceNode, 50, 5),
		use(d2, "chat", benWho, "answer", "gemma", PlaceNode, 300, 30),
		use(d2, "chat", WhoApp, "warm-up", "gemma", PlaceNode, 7, 1),
		use(d2, "ai-api", "key:3", "", "gemma", PlaceNode, 40, 4),
		outside, unpriced, search,
	}); err != nil {
		t.Fatal(err)
	}
	rows, total, err := s.Usage(UsageQuery{From: d1, To: d2, By: []string{"who"}})
	if err != nil {
		t.Fatal(err)
	}
	if total.Requests != 8 || total.InputTokens != 1707 || total.CachedTokens != 400 || total.CostUSD != 0.0025 ||
		total.CostUnknown != 1 {
		t.Fatalf("total %+v", total)
	}
	byWho := map[string]UsageRow{}
	for _, row := range rows {
		byWho[row.Who] = row
	}
	if len(rows) != 4 || byWho[adaWho].Requests != 5 || byWho[benWho].InputTokens != 300 ||
		byWho[WhoApp].Requests != 1 || byWho["key:3"].OutputTokens != 4 {
		t.Fatalf("by who %+v", rows)
	}
	// One app, one day, by part: Chat's answers and patbot apart.
	rows, _, _ = s.Usage(UsageQuery{From: d2, To: d2, By: []string{"part"}, App: "chat", Who: adaWho})
	if len(rows) != 2 || *rows[0].Part != "answer" || rows[0].Requests != 3 || *rows[1].Part != "patbot" {
		t.Fatalf("by part %+v", rows)
	}
	// Outside models alone, by where.
	rows, _, _ = s.Usage(UsageQuery{From: d1, To: d2, By: []string{"where"}, Place: "outside"})
	if len(rows) != 2 || rows[0].Place != "openrouter" {
		t.Fatalf("outside %+v", rows)
	}
	// By day, with the app's title.
	rows, _, _ = s.Usage(UsageQuery{From: d1, To: d2, By: []string{"day", "app"}})
	if len(rows) != 3 || rows[0].AppTitle == "" {
		t.Fatalf("by day and app %+v", rows)
	}
	// By month: both days are December's. And one model alone.
	rows, _, _ = s.Usage(UsageQuery{From: d1, To: d2, By: []string{"month", "who"}, Model: "gemma"})
	if len(rows) != 4 || rows[0].Month != "2026-12" || rows[0].Day != "" || rows[0].Who != adaWho { // most tokens first (ORDER BY SUM(tokens) DESC): ada's 385
		t.Fatalf("by month %+v", rows)
	}
	if _, _, err := s.Usage(UsageQuery{From: d1, To: d2, By: []string{"content"}}); err != ErrBadQuery {
		t.Fatalf("grouped by %v", err)
	}
	// The log has every request, the search too, which isn't in the totals.
	if log, _ := s.APIRequests(100, 0, "chat"); len(log) != 8 {
		t.Fatalf("log %d", len(log))
	}
}

func TestRemovingSomeoneFoldsTheirUseIntoRemovedPeople(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Claim("ada", "hash", nil, Audit{}); err != nil {
		t.Fatal(err)
	}
	ben, err := s.AddPerson(NewPerson{Username: "ben", Name: "Ben", Role: RoleMember, Apps: []string{"chat"}}, "hash", Audit{})
	if err != nil {
		t.Fatal(err)
	}
	cy, err := s.AddPerson(NewPerson{Username: "cy", Name: "Cy", Role: RoleMember, Apps: []string{"chat"}}, "hash", Audit{})
	if err != nil {
		t.Fatal(err)
	}
	day := "2026-12-08"
	own := use(day, "ai-api", WhoPerson+ben.UID, "", "gemma", PlaceNode, 5, 5)
	own.Person, own.Key = ben.UID, "Ben"
	s.AddAPIRequests([]APIRequest{
		use(day, "chat", WhoPerson+ben.UID, "answer", "gemma", PlaceNode, 100, 10),
		use(day, "chat", WhoPerson+cy.UID, "answer", "gemma", PlaceNode, 50, 5),
		own,
	})
	if _, err := s.RemovePerson(ben.UID, Audit{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemovePerson(cy.UID, Audit{}); err != nil {
		t.Fatal(err)
	}
	rows, total, _ := s.Usage(UsageQuery{From: day, To: day, By: []string{"who", "app"}})
	if total.InputTokens != 155 || len(rows) != 2 {
		t.Fatalf("%+v", rows)
	}
	for _, row := range rows {
		if row.Who != WhoGone || row.WhoName != "" {
			t.Fatalf("still named: %+v", row)
		}
	}
	if rows[0].App != "chat" || rows[0].Requests != 2 || rows[0].InputTokens != 150 {
		t.Fatalf("not together: %+v", rows)
	}
	log, _ := s.APIRequests(10, 0, "ai-api")
	if len(log) != 1 || log[0].Person != "" || log[0].Key != "" {
		t.Fatalf("the log still names them: %+v", log)
	}

	// A request that began before they were removed, written after (an answer still streaming, a batch not yet
	// written), is removed people's too, and its log line names nobody.
	late := use(day, "ai-api", WhoPerson+ben.UID, "", "gemma", PlaceNode, 1, 1)
	late.Person, late.Key, late.WhoName = ben.UID, "Ben", "Ben"
	if err := s.AddAPIRequests([]APIRequest{late, use(day, "chat", WhoPerson+cy.UID, "answer", "gemma", PlaceNode, 2, 2)}); err != nil {
		t.Fatal(err)
	}
	rows, _, _ = s.Usage(UsageQuery{From: day, To: day, By: []string{"who", "app"}})
	for _, row := range rows {
		if row.Who != WhoGone || row.WhoName != "" {
			t.Fatalf("a late line named them: %+v", row)
		}
	}
	log, _ = s.APIRequests(10, 0, "ai-api")
	if len(log) != 2 || log[0].Person != "" || log[0].Key != "" {
		t.Fatalf("a late line in the log names them: %+v", log)
	}
}

func TestUsageKeepsItsRowsWithinBounds(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Totals are kept from the first of the month 12 months ago; the log 30 days.
	from, _ := time.Parse("2006-01-02", usageFrom(time.Now(), time.UTC))
	old, first := from.AddDate(0, 0, -1).Format("2006-01-02"), from.Format("2006-01-02")
	today := time.Now().UTC().Format("2006-01-02")
	s.AddAPIRequests([]APIRequest{use(old, "chat", WhoApp, "", "gemma", PlaceNode, 1, 1), use(first, "chat", WhoApp, "", "gemma", PlaceNode, 1, 1)})
	s.AddAPIRequests([]APIRequest{use(today, "chat", WhoApp, "", "gemma", PlaceNode, 1, 1)})
	rows, _, _ := s.Usage(UsageQuery{From: "2000-01-01", To: today, By: []string{"day"}})
	if len(rows) != 2 || rows[0].Day != first || rows[1].Day != today {
		t.Fatalf("not kept 13 months: %+v", rows)
	}
	if asked := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-UsageDays); asked.Before(from) {
		t.Fatalf("13 months are less than the %d days a question may ask for", UsageDays)
	}
	// With nothing written, pruning still forgets on time.
	s.db.Exec(`UPDATE ai_usage SET day = ? WHERE day = ?`, old, first)
	s.db.Exec(`UPDATE ai_requests SET at = ?`, time.Now().UTC().AddDate(0, 0, -RequestDays-1).Format(time.RFC3339))
	if err := s.PruneUse(); err != nil {
		t.Fatal(err)
	}
	rows, _, _ = s.Usage(UsageQuery{From: "2000-01-01", To: today, By: []string{"day"}})
	if log, _ := s.APIRequests(10, 0, ""); len(rows) != 1 || len(log) != 0 {
		t.Fatalf("not pruned: %+v, %d log lines", rows, len(log))
	}
	// Past its rows, the oldest days go first.
	batch := []APIRequest{}
	for i := 0; i < usageKeep; i++ {
		batch = append(batch, use(today, "chat", fmt.Sprintf("key:%d", i), "", "gemma", PlaceNode, 1, 1))
	}
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	s.AddAPIRequests([]APIRequest{use(yesterday, "chat", WhoApp, "", "gemma", PlaceNode, 1, 1)})
	s.AddAPIRequests(batch)
	rows, _, _ = s.Usage(UsageQuery{From: "2000-01-01", To: today, By: []string{"day"}})
	if len(rows) != 1 || rows[0].Day != today {
		t.Fatalf("the oldest day wasn't dropped: %+v", rows)
	}
}

func TestTheNodesZone(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, name := s.Zone(); name != "UTC" {
		t.Fatalf("%s", name)
	}
	if _, err := s.SetZone("Mars/Olympus", Audit{}); err != ErrBadZone {
		t.Fatalf("%v", err)
	}
	zone, err := s.SetZone("America/Toronto", Audit{})
	if err != nil {
		t.Fatal(err)
	}
	if _, name := s.Zone(); name != "America/Toronto" {
		t.Fatalf("%s", name)
	}
	// 03:00 UTC on the 8th is still the 7th in Toronto.
	at := time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)
	if Day(at, zone) != "2026-12-07" || Day(at, time.UTC) != "2026-12-08" {
		t.Fatalf("%s", Day(at, zone))
	}
}
