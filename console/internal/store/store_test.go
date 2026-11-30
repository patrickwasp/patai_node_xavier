package store

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestAFormatThisReleaseCantReadIsTheReleasesFault(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE meta SET value = ? WHERE key = 'state_format'`, strconv.Itoa(FormatReadsUpTo+1)); err != nil {
		t.Fatal(err)
	}
	s.Close()
	_, err = Open(dir)
	if !errors.Is(err, ErrIncompatible) {
		t.Fatalf("got %v", err)
	}
	if IsStorageFault(err) {
		t.Fatal("a bad release would hide in recovery mode")
	}
}

func TestDamageIsAStorageFault(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "console.db"), []byte("this isn't a database, and it's long enough to notice"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Open(dir)
	if err == nil || !IsStorageFault(err) {
		t.Fatalf("got %v", err)
	}
}

func TestAMissingDirectoryIsAStorageFault(t *testing.T) {
	_, err := Open(filepath.Join(t.TempDir(), "gone"))
	if err == nil || !IsStorageFault(err) {
		t.Fatalf("got %v", err)
	}
}

func TestStateFormatIsWrittenForTheInstallCheck(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	data, err := os.ReadFile(filepath.Join(dir, "state-format"))
	if err != nil || string(data) != strconv.Itoa(FormatWrites)+"\n" {
		t.Fatalf("%q, %v", data, err)
	}
}

func TestReopeningKeepsWhatWasWritten(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Claim("ada", "hash", []string{"code"}, Audit{BootID: "b"}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	owned, err := s.HasOwner()
	if err != nil || !owned {
		t.Fatalf("owner lost: %v", err)
	}
	if _, err := s.Claim("eve", "hash", nil, Audit{}); !errors.Is(err, ErrClaimed) {
		t.Fatalf("got %v", err)
	}
}

func TestAuditIsBounded(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tx, _ := s.db.Begin()
	old := time.Now().UTC().Add(-accountKeep - time.Hour).Format(time.RFC3339)
	for i, row := range []struct{ kind, at string }{{KindNode, now()}, {KindAccount, old}, {KindAccount, now()}} {
		if _, err := tx.Exec(`INSERT INTO trail (seq, boot_id, at, kind, actor, origin, source, way, action, target, person,
			device, session, app, result) VALUES (?, 'b', ?, ?, 'a', 'local', 's', '', 'x', '', '', '', '', '', 'ok')`,
			i+1, row.at, row.kind); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(`UPDATE sqlite_sequence SET seq = ? WHERE name = 'trail'`, auditKeep+499); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	if err := s.AddAudit(Audit{BootID: "b"}); err != nil {
		t.Fatal(err)
	}
	var nodes, accounts int
	s.db.QueryRow(`SELECT count(*) FROM trail WHERE kind = 'node'`).Scan(&nodes)
	s.db.QueryRow(`SELECT count(*) FROM trail WHERE kind = 'account'`).Scan(&accounts)
	if nodes != 1 || accounts != 1 {
		t.Fatalf("%d node and %d account entries kept, want 1 and 1: the oldest node entry and the account entry past 90 days should have gone", nodes, accounts)
	}
}

func TestRepeatedRefusalsAreCountedAndBounded(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	refusal := Audit{Kind: KindAccount, Action: "sign-in", Result: "wrong password", Source: "203.0.113.9", Person: "p"}
	for range 5 {
		s.AddAudit(refusal)
	}
	other := refusal
	other.Source = "203.0.113.10"
	s.AddAudit(other)
	list, _ := s.Audits(AuditFilter{Kind: KindAccount})
	if len(list) != 2 || list[1].Count != 5 || list[0].Count != 1 {
		t.Fatalf("%+v", list)
	}
	// Past the cap, the oldest refusals go first.
	tx, _ := s.db.Begin()
	for i := range refusalMax + 10 {
		tx.Exec(`INSERT INTO trail (boot_id, at, kind, actor, origin, source, way, action, target, person, device, session,
			app, result) VALUES ('b', ?, 'account', '', '', ?, '', 'sign-in', '', '', '', '', '', 'unknown name')`, now(), strconv.Itoa(i))
	}
	tx.Commit()
	if err := s.PruneTrail(time.Now()); err != nil {
		t.Fatal(err)
	}
	var refused int
	s.db.QueryRow(`SELECT count(*) FROM trail WHERE kind = 'account' AND result != 'ok'`).Scan(&refused)
	if refused != refusalMax {
		t.Fatalf("%d refusals kept", refused)
	}
}

func TestSnapshot(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	backup, _, _ := s.CreateJob(Job{Kind: "backup", Target: "now", Actor: "ada", BootID: "b"}, "k1", Audit{BootID: "b"})
	other, _, _ := s.CreateJob(Job{Kind: "model-fetch", Target: "x", Actor: "ada", BootID: "b"}, "k2", Audit{BootID: "b"})
	s.SetJob(backup.ID, JobRunning, "", "b")
	path := filepath.Join(dir, "copy.db")
	if err := s.Snapshot(path, backup.ID); err != nil {
		t.Fatal(err)
	}
	copied, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	copied.Close()
	restored := t.TempDir()
	data, _ := os.ReadFile(path)
	os.WriteFile(filepath.Join(restored, "console.db"), data, 0o600)
	r, err := Open(restored)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if j, _ := r.Job(backup.ID); j.State != JobSucceeded {
		t.Fatalf("the backup's own job: %+v", j)
	}
	if j, _ := r.Job(other.ID); j.State != JobFailed {
		t.Fatalf("an open job: %+v", j)
	}
	if j, _ := s.Job(backup.ID); j.State != JobRunning {
		t.Fatalf("the live database changed: %+v", j)
	}
}
