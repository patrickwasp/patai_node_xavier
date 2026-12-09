package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestClaimMakesAPerson(t *testing.T) {
	s := openTest(t)
	if _, err := s.Claim("Ada", "hash", []string{"c"}, Audit{BootID: "b"}); err != nil {
		t.Fatal(err)
	}
	p, err := s.PersonByUsername("ada")
	if err != nil || p.Role != RoleOwner || p.UID == "" || p.Name != "Ada" || !p.Has("chat") {
		t.Fatalf("%+v %v", p, err)
	}
	if !s.HadRecoveryCodes(p.UID) {
		t.Fatal("claim gives recovery codes")
	}
	list, _ := s.Audits(AuditFilter{})
	if list[0].Action != "" && list[0].Person != p.UID || list[0].Actor != "person:"+p.UID || list[0].ActorName != "Ada" {
		t.Fatalf("%+v", list[0])
	}
}

func TestAnAccountWithoutAPersonGetsOne(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.db.Exec(`INSERT INTO users (name, role, password_hash, created_at) VALUES ('old', 'owner', 'h', 't')`)
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if p, err := s.PersonByUsername("old"); err != nil || p.UID == "" || p.Name != "old" {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestPeopleAndTheirApps(t *testing.T) {
	s := openTest(t)
	s.Claim("ada", "h", nil, Audit{})
	sam, err := s.AddPerson(NewPerson{Username: "Sam", Name: "Sam", Role: RoleMember, Apps: []string{"chat", "chat"}, MustChange: true}, "h", Audit{Kind: KindAccount, Action: "person-add"})
	if err != nil {
		t.Fatal(err)
	}
	if sam.Username != "sam" || !sam.MustChange || !slices.Equal(sam.Apps, []string{"chat"}) || !sam.Has("chat") || sam.Has("photos") {
		t.Fatalf("%+v", sam)
	}
	if _, err := s.AddPerson(NewPerson{Username: "sam", Role: RoleMember}, "h", Audit{}); !errors.Is(err, ErrExists) {
		t.Fatalf("got %v", err)
	}
	sam, _ = s.SetApps(sam.UID, []string{"photos"}, Audit{})
	if !slices.Equal(sam.Apps, []string{"photos"}) {
		t.Fatalf("%+v", sam.Apps)
	}
	sam, _ = s.Rename(sam.UID, "Samuel", Audit{})
	people, _ := s.People()
	if len(people) != 2 || people[0].Username != "ada" || people[1].Name != "Samuel" {
		t.Fatalf("%+v", people)
	}
	list, _ := s.Audits(AuditFilter{Person: sam.UID})
	if len(list) != 3 || list[2].Action != "person-add" || list[0].PersonName != "Samuel" {
		t.Fatalf("%+v", list)
	}
}

func TestThereIsAlwaysAnOwner(t *testing.T) {
	s := openTest(t)
	s.Claim("ada", "h", nil, Audit{})
	ada, _ := s.PersonByUsername("ada")
	if _, err := s.SetRole(ada.UID, RoleMember, Audit{}); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("got %v", err)
	}
	if _, err := s.RemovePerson(ada.UID, Audit{}); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("got %v", err)
	}
	bo, _ := s.AddPerson(NewPerson{Username: "bo", Role: RoleOwner}, "h", Audit{})
	if _, err := s.SetRole(ada.UID, RoleMember, Audit{}); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.RecoveryCodesLeft(ada.ID); n != 0 {
		t.Fatal("a member keeps no recovery codes")
	}
	if _, err := s.RemovePerson(bo.UID, Audit{}); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("got %v", err)
	}
}

func TestRemovingSomeoneEndsTheirSessionsAndTheTrailForgetsTheirName(t *testing.T) {
	s := openTest(t)
	s.Claim("ada", "h", nil, Audit{})
	sam, _ := s.AddPerson(NewPerson{Username: "sam", Name: "Sam", Role: RoleMember}, "h", Audit{Kind: KindAccount, Action: "person-add"})
	s.CreateSession(Session{Hash: "s1", UserID: sam.ID, Kind: "browser", Device: "Firefox", Address: "10.0.0.9", Way: "lan"},
		Audit{Kind: KindAccount, Action: "sign-in", Person: sam.UID, Actor: "person:" + sam.UID})
	ended, err := s.RemovePerson(sam.UID, Audit{Kind: KindAccount, Action: "person-remove"})
	if err != nil || !slices.Equal(ended, []string{"s1"}) {
		t.Fatalf("%v %v", ended, err)
	}
	if _, err := s.SessionByHash("s1"); !errors.Is(err, ErrNotFound) {
		t.Fatal("their session stayed")
	}
	list, _ := s.Audits(AuditFilter{Person: sam.UID})
	for _, a := range list {
		if a.PersonName != RemovedPerson {
			t.Fatalf("%+v", a)
		}
		if a.Action == "sign-in" && a.ActorName != RemovedPerson {
			t.Fatalf("%+v", a)
		}
	}
}

func TestSessions(t *testing.T) {
	s := openTest(t)
	s.Claim("ada", "h", nil, Audit{})
	ada, _ := s.PersonByUsername("ada")
	for _, h := range []string{"a", "b", "c"} {
		if _, err := s.CreateSession(Session{Hash: h, UserID: ada.ID, Kind: "browser", Device: "d", Address: "x", Way: "lan"}, Audit{}); err != nil {
			t.Fatal(err)
		}
	}
	later := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	if err := s.TouchSessions(map[string]Touch{"a": {UsedAt: later, Apps: []string{"chat"}}, "gone": {UsedAt: later}}); err != nil {
		t.Fatal(err)
	}
	list, _ := s.SessionsOf(ada.ID)
	if len(list) != 3 || list[0].Hash != "a" || !slices.Equal(list[0].Apps, []string{"chat"}) {
		t.Fatalf("%+v", list)
	}
	ended, _ := s.EndSessionsOf(ada.ID, "a", Audit{})
	slices.Sort(ended)
	if !slices.Equal(ended, []string{"b", "c"}) {
		t.Fatalf("%v", ended)
	}
	if _, err := s.EndSessionByID(ada.ID+1, list[0].ID, Audit{}); !errors.Is(err, ErrNotFound) {
		t.Fatal("someone else's session")
	}
	stale, _ := s.EndStaleSessions(time.Now().Add(SessionLife+2*time.Hour), "b")
	if !slices.Equal(stale, []string{"a"}) {
		t.Fatalf("%v", stale)
	}
}

func TestABackupHasNoSessions(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	defer s.Close()
	s.Claim("ada", "h", nil, Audit{})
	ada, _ := s.PersonByUsername("ada")
	s.CreateSession(Session{Hash: "a", UserID: ada.ID, Kind: "phone", How: "password"}, Audit{})
	job, _, _ := s.CreateJob(Job{Kind: "backup", Target: "now", Actor: "ada", BootID: "b"}, "k", Audit{})
	path := filepath.Join(dir, "copy.db")
	if err := s.Snapshot(path, job.ID); err != nil {
		t.Fatal(err)
	}
	restored := t.TempDir()
	data, _ := os.ReadFile(path)
	os.WriteFile(filepath.Join(restored, "console.db"), data, 0o600)
	r, err := Open(restored)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := r.SessionByHash("a"); !errors.Is(err, ErrNotFound) {
		t.Fatal("a session came back with a restore")
	}
	var steps int
	r.db.QueryRow(`SELECT count(*) FROM session_steps`).Scan(&steps)
	if steps != 0 {
		t.Fatal("how a session signed in came back with a restore")
	}
	// A new session takes the first id again, and signs in.
	if _, err := r.CreateSession(Session{Hash: "b", UserID: ada.ID, Kind: "browser", How: "passkey"}, Audit{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PersonByUsername("ada"); err != nil {
		t.Fatal(err)
	}
}
