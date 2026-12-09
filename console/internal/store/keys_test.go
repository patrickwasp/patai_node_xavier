package store

import (
	"fmt"
	"testing"
	"time"
)

func TestKeysScopeAndIDs(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	free, err := s.CreateKey(Token{Name: "free"}, "h1", Limits{}, Audit{})
	if err != nil || free.Scope != KeyScope {
		t.Fatalf("%+v %v", free, err)
	}
	held, err := s.CreateKey(Token{Name: "held"}, "h2", Limits{TokensPerDay: 5}, Audit{})
	if err != nil || held.Scope != KeyScope {
		t.Fatalf("%+v %v", held, err)
	}
	if err := s.SetLimits(free.ID, Limits{APIs: []string{"chat"}}, Audit{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.TokenByHash("h1"); got.Scope != KeyScope {
		t.Fatalf("%+v", got)
	}
	// A new key never takes a deleted one's id, and with it its usage.
	s.AddAPIRequests([]APIRequest{{At: time.Now().UTC().Format(time.RFC3339Nano), Day: Day(time.Now(), time.UTC),
		KeyID: held.ID, Key: "held", Who: fmt.Sprintf("%s%d", WhoKey, held.ID), Model: "m", InputTokens: 9}})
	if err := s.DeleteToken(held.ID, Audit{}); err != nil {
		t.Fatal(err)
	}
	next, err := s.CreateKey(Token{Name: "next"}, "h3", Limits{}, Audit{})
	if err != nil || next.ID <= held.ID {
		t.Fatalf("%+v %v", next, err)
	}
	if tokens, _, _ := s.UsedOn(Day(time.Now(), time.UTC), next.ID); tokens != 0 {
		t.Fatalf("inherited %d tokens", tokens)
	}
	keys, _ := s.Keys()
	if len(keys) != 2 {
		t.Fatalf("%+v", keys)
	}
}

func TestDailyTotalsOutliveTheLog(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at, day := time.Now().UTC().Format(time.RFC3339Nano), Day(time.Now(), time.UTC)
	line := APIRequest{At: at, Day: day, App: "ai-api", KeyID: 7, Key: "k", Who: "key:7", Model: "m", Place: PlaceNode}
	ok, refused, images := line, line, line
	ok.InputTokens, ok.OutputTokens, ok.Status = 10, 5, 200
	refused.Status = 429
	images.Images, images.Status = 2, 200
	s.AddAPIRequests([]APIRequest{ok, refused, images})
	// A flood of other lines pushes these out of the log.
	if _, err := s.db.Exec(`DELETE FROM ai_requests`); err != nil {
		t.Fatal(err)
	}
	tokens, n, err := s.UsedOn(day, 7)
	if err != nil || tokens != 15 || n != 2 {
		t.Fatalf("%d %d %v", tokens, n, err)
	}
	usage, total, _ := s.Usage(UsageQuery{From: day, To: day, By: []string{"who"}})
	if len(usage) != 1 || usage[0].Requests != 3 || usage[0].Errors != 1 || total.Requests != 3 {
		t.Fatalf("%+v %+v", usage, total)
	}
}
