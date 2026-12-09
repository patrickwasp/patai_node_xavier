// Package store is the console's state on /persist: the node's people, their sessions, tokens, jobs and the audit
// trail, and the API platform's key limits and request log, in SQLite.
//
// Both slots share this file, so a rollback runs an older release against what a newer one wrote
// (docs/console.md, State). Changes to the schema are additive, and the state format is declared in
// STATE_FORMAT beside this module, which bundle/hook checks before an install.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// State format this release reads and writes. Keep in step with ../../STATE_FORMAT.
const (
	// 2 has two-step sign-in (patai_docs notes/two-step.md): a release that reads only 1 would let someone with an
	// authenticator in with their password alone, so it can't be installed over it.
	FormatWrites    = 2
	FormatReadsFrom = 1
	FormatReadsUpTo = 2
)

// 64 MB of the 232 MB usable on /persist, in 4 KiB pages.
const maxPages = 16384

// Roughly 4 MB of what owners change on the node, and what's dropped first when space runs short.
const auditKeep = 20000

// How long the trail keeps account events, which carry a device and an address (patai_docs notes/people.md, 10), and
// how many at most: refusals come from anywhere once a node has a public name, so they're bounded by number too, and go
// first when space runs short.
const (
	accountKeep  = 90 * 24 * time.Hour
	accountMax   = 50000
	refusalMax   = 10000
	repeatWindow = time.Minute
	// A token the node doesn't know comes from a device that keeps trying, unthrottled, so its refusals are counted on
	// one entry an hour.
	unknownTokenWindow = time.Hour
)

// UnknownToken is the result of a request with a bearer token the node doesn't know, or one that ran out.
const UnknownToken = "unknown token"

var (
	ErrIncompatible = errors.New("state format not readable by this release")
	ErrClaimed      = errors.New("node is already claimed")
	ErrLastOwner    = errors.New("a node must keep one owner")
	ErrNotFound     = errors.New("not found")
	ErrExists       = errors.New("name is already in use")
)

type Store struct {
	db  *sql.DB
	dir string
}

const schema = `
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL UNIQUE,
	role TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS recovery_codes (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	code_hash TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS tokens (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL UNIQUE,
	scope TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	created_by TEXT NOT NULL,
	created_at TEXT NOT NULL,
	expires_at TEXT
);
CREATE TABLE IF NOT EXISTS jobs (
	id INTEGER PRIMARY KEY,
	kind TEXT NOT NULL,
	target TEXT NOT NULL,
	actor TEXT NOT NULL,
	idempotency_key TEXT NOT NULL UNIQUE,
	state TEXT NOT NULL,
	result TEXT NOT NULL DEFAULT '',
	boot_id TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS key_limits (
	token_id INTEGER PRIMARY KEY REFERENCES tokens(id) ON DELETE CASCADE,
	apis TEXT NOT NULL,
	max_concurrent INTEGER NOT NULL,
	max_body INTEGER NOT NULL,
	tokens_per_day INTEGER NOT NULL,
	images_per_day INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS ai_requests (
	id INTEGER PRIMARY KEY,
	at TEXT NOT NULL,
	day TEXT NOT NULL,
	app TEXT NOT NULL,
	key_id INTEGER NOT NULL,
	key_name TEXT NOT NULL,
	person TEXT NOT NULL,
	part TEXT NOT NULL,
	place TEXT NOT NULL,
	api TEXT NOT NULL,
	endpoint TEXT NOT NULL,
	model TEXT NOT NULL,
	status INTEGER NOT NULL,
	input_tokens INTEGER NOT NULL,
	cached_tokens INTEGER NOT NULL,
	output_tokens INTEGER NOT NULL,
	images INTEGER NOT NULL,
	millis INTEGER NOT NULL,
	model_ms INTEGER NOT NULL,
	cost_micros INTEGER NOT NULL,
	cost TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS ai_requests_day ON ai_requests (day);
CREATE INDEX IF NOT EXISTS ai_requests_person ON ai_requests (person) WHERE person != '';
CREATE TABLE IF NOT EXISTS people (
	user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	uid TEXT NOT NULL UNIQUE,
	display_name TEXT NOT NULL,
	must_change INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS person_apps (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	app TEXT NOT NULL,
	PRIMARY KEY (user_id, app)
);
CREATE TABLE IF NOT EXISTS sessions (
	id INTEGER PRIMARY KEY,
	token_hash TEXT NOT NULL UNIQUE,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	kind TEXT NOT NULL,
	device TEXT NOT NULL,
	address TEXT NOT NULL,
	way TEXT NOT NULL,
	apps TEXT NOT NULL DEFAULT '',
	setup INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	used_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions (user_id);
CREATE TABLE IF NOT EXISTS oidc_refresh (
	token_hash TEXT PRIMARY KEY,
	chain TEXT NOT NULL,
	client TEXT NOT NULL,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
	scopes TEXT NOT NULL,
	auth_time INTEGER NOT NULL,
	used INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS oidc_refresh_chain ON oidc_refresh (chain);
CREATE INDEX IF NOT EXISTS oidc_refresh_session ON oidc_refresh (session_id);
CREATE INDEX IF NOT EXISTS oidc_refresh_user ON oidc_refresh (user_id, client);
CREATE TABLE IF NOT EXISTS trail (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	boot_id TEXT NOT NULL,
	at TEXT NOT NULL,
	kind TEXT NOT NULL,
	actor TEXT NOT NULL,
	origin TEXT NOT NULL,
	source TEXT NOT NULL,
	way TEXT NOT NULL,
	action TEXT NOT NULL,
	target TEXT NOT NULL,
	person TEXT NOT NULL,
	device TEXT NOT NULL,
	session TEXT NOT NULL,
	app TEXT NOT NULL,
	result TEXT NOT NULL,
	count INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS trail_kind ON trail (kind, seq);
CREATE TABLE IF NOT EXISTS authenticators (
	user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	secret TEXT NOT NULL,
	pending TEXT NOT NULL,
	on_since TEXT,
	last_step INTEGER NOT NULL,
	offset_steps INTEGER NOT NULL,
	recovered INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS wrong_codes (
	user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	fails INTEGER NOT NULL,
	wait_until TEXT NOT NULL,
	unseen INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS passkeys (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	credential_id TEXT NOT NULL UNIQUE,
	rp_id TEXT NOT NULL,
	credential TEXT NOT NULL,
	device TEXT NOT NULL,
	created_at TEXT NOT NULL,
	used_at TEXT
);
CREATE INDEX IF NOT EXISTS passkeys_user ON passkeys (user_id);
CREATE TABLE IF NOT EXISTS session_steps (
	session_id INTEGER PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
	how TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS trail_person ON trail (person, seq);
CREATE TABLE IF NOT EXISTS ai_usage (
	day TEXT NOT NULL,
	app TEXT NOT NULL,
	app_title TEXT NOT NULL,
	who TEXT NOT NULL,
	who_name TEXT NOT NULL,
	part TEXT NOT NULL,
	model TEXT NOT NULL,
	place TEXT NOT NULL,
	requests INTEGER NOT NULL,
	errors INTEGER NOT NULL,
	input_tokens INTEGER NOT NULL,
	cached_tokens INTEGER NOT NULL,
	output_tokens INTEGER NOT NULL,
	images INTEGER NOT NULL,
	model_ms INTEGER NOT NULL,
	cost_micros INTEGER NOT NULL,
	cost_unknown INTEGER NOT NULL,
	PRIMARY KEY (day, app, who, part, model, place)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS ai_usage_who ON ai_usage (who, day);
`

// Dir is the folder the store is in, /persist/console on a unit, where what's kept beside it goes.
func (s *Store) Dir() string { return s.dir }

// Open opens or creates the store. The returned error says which kind of fault it was, through
// IsStorageFault, because a storage fault isn't the release's fault and a bad schema is.
func Open(dir string) (*Store, error) {
	path := filepath.Join(dir, "console.db")
	dsn := "file:" + path + "?_txlock=immediate" +
		"&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=busy_timeout(5000)" +
		"&_pragma=foreign_keys(1)&_pragma=journal_size_limit(4194304)&_pragma=wal_autocheckpoint(256)" +
		fmt.Sprintf("&_pragma=max_page_count(%d)", maxPages)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One writer, one connection: the unit has one person at a time, and the pragmas are per connection.
	db.SetMaxOpenConns(1)
	s := &Store{db: db, dir: dir}
	if err := s.prepare(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) prepare() error {
	if err := s.db.Ping(); err != nil {
		return err
	}
	var quick string
	if err := s.db.QueryRow("PRAGMA quick_check(1)").Scan(&quick); err != nil {
		return err
	}
	if quick != "ok" {
		return fmt.Errorf("quick_check: %s: %w", quick, errCorrupt)
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		return err
	}
	var stored string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = 'state_format'`).Scan(&stored)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return err
	default:
		format, err := strconv.Atoi(stored)
		if err != nil || format < FormatReadsFrom || format > FormatReadsUpTo {
			return fmt.Errorf("%w: stored %q, reads %d to %d", ErrIncompatible, stored, FormatReadsFrom, FormatReadsUpTo)
		}
	}
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	if err := s.everyoneIsAPerson(); err != nil {
		return err
	}
	if _, err := s.db.Exec(`INSERT INTO meta (key, value) VALUES ('state_format', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, strconv.Itoa(FormatWrites)); err != nil {
		return err
	}
	// bundle/hook reads this from a shell, before an install, with no SQLite on hand.
	return writeFileSync(filepath.Join(s.dir, "state-format"), strconv.Itoa(FormatWrites)+"\n")
}

func writeFileSync(path, content string) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err = f.WriteString(content); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

var errCorrupt = errors.New("database is corrupt")

// IsStorageFault says whether an error from Open means the storage is bad rather than this release.
func IsStorageFault(err error) bool {
	if errors.Is(err, errCorrupt) || errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
		return true
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() & 0xff {
		case 8, 10, 11, 13, 14, 26: // READONLY, IOERR, CORRUPT, FULL, CANTOPEN, NOTADB
			return true
		}
	}
	return false
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) tx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// Audit is one entry of the audit trail: what an owner changed on the node (Kind "node"), or something that happened to
// an account (Kind "account"): a sign-in, a sign-out, a code, a change to someone. Time alone can't order it: a unit may
// not know the date, so the boot id and sequence number do (docs/console.md, Clock).
//
// A person is written by their id, never their name, which would outlive them: Actor as "person:<id>" for one who did
// something, and Person for whom it was about. The list shows their names while they're here (patai_docs
// notes/people.md, decision 12).
type Audit struct {
	Seq     int64  `json:"seq"`
	BootID  string `json:"boot_id"`
	At      string `json:"at"`
	Kind    string `json:"kind"`
	Actor   string `json:"actor"`
	Origin  string `json:"origin"`
	Source  string `json:"source"` // the address it came from: IPv4 whole, IPv6 to its /64
	Way     string `json:"way"`    // lan, tailnet, domain, relay or unit
	Action  string `json:"action"`
	Target  string `json:"target"`
	Person  string `json:"person"`
	Device  string `json:"device"`
	Session string `json:"session"` // a short id, never the session's secret
	App     string `json:"app"`
	Result  string `json:"result"`
	// Count is how many times it happened: a refusal repeated from one address within a minute is one entry.
	Count int `json:"count"`

	// Filled by the list from People: whom Actor and Person name now.
	ActorName  string `json:"actor_name,omitempty"`
	PersonName string `json:"person_name,omitempty"`
}

// Kinds of entry.
const (
	KindNode    = "node"
	KindAccount = "account"
)

func addAudit(tx *sql.Tx, a Audit) error {
	if a.Kind == "" {
		a.Kind = KindNode
	}
	// A refusal repeated from the same address, for the same reason and person, within a minute (an hour for an unknown
	// token) is counted on the entry it repeats rather than written again.
	if a.Kind == KindAccount && a.Result != "ok" {
		window := repeatWindow
		if a.Result == UnknownToken {
			window = unknownTokenWindow
		}
		since := time.Now().UTC().Add(-window).Format(time.RFC3339)
		res, err := tx.Exec(`UPDATE trail SET count = count + 1 WHERE seq = (SELECT seq FROM trail WHERE kind = ? AND
			action = ? AND result = ? AND source = ? AND person = ? AND app = ? AND at >= ? ORDER BY seq DESC LIMIT 1)`,
			a.Kind, a.Action, a.Result, a.Source, a.Person, a.App, since)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
	}
	res, err := tx.Exec(`INSERT INTO trail (boot_id, at, kind, actor, origin, source, way, action, target, person, device,
		session, app, result) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.BootID, now(), a.Kind, a.Actor, a.Origin,
		a.Source, a.Way, a.Action, a.Target, a.Person, a.Device, a.Session, a.App, a.Result)
	if err != nil {
		return err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if seq%500 != 0 {
		return nil
	}
	return pruneTrail(tx, time.Now())
}

// pruneTrail keeps what owners change to its newest entries, and account events to 90 days and a number, refusals
// first. The 90 days go by the clock unless it's behind the newest entry, which says it was set back.
func pruneTrail(tx *sql.Tx, at time.Time) error {
	if _, err := tx.Exec(`DELETE FROM trail WHERE kind = ? AND seq <= (SELECT COALESCE(MAX(seq), 0) FROM trail
		WHERE kind = ?) - ?`, KindNode, KindNode, auditKeep); err != nil {
		return err
	}
	for _, cap := range []struct {
		where string
		keep  int
	}{{"kind = 'account' AND result != 'ok'", refusalMax}, {"kind = 'account'", accountMax}} {
		if _, err := tx.Exec(`DELETE FROM trail WHERE `+cap.where+` AND seq < (SELECT COALESCE(MIN(seq), 0) FROM
			(SELECT seq FROM trail WHERE `+cap.where+` ORDER BY seq DESC LIMIT ?))`, cap.keep); err != nil {
			return err
		}
	}
	var newest string
	tx.QueryRow(`SELECT COALESCE(MAX(at), '') FROM trail`).Scan(&newest)
	stamp := at.UTC().Format(time.RFC3339)
	if newest > stamp {
		return nil
	}
	_, err := tx.Exec(`DELETE FROM trail WHERE kind = ? AND at < ?`, KindAccount, at.UTC().Add(-accountKeep).Format(time.RFC3339))
	return err
}

// PruneTrail runs the trail's limits now, as the console does daily, so 90 days is 90 days on a quiet node too.
func (s *Store) PruneTrail(at time.Time) error {
	return s.tx(func(tx *sql.Tx) error { return pruneTrail(tx, at) })
}

// AddAudit records something that changes nothing else here, such as a refused sign-in.
func (s *Store) AddAudit(a Audit) error {
	return s.tx(func(tx *sql.Tx) error { return addAudit(tx, a) })
}

// AuditFilter narrows the trail. Empty fields don't.
type AuditFilter struct {
	Kind, Action, Person, Result, Source, Since string
	Before                                      int64 // a sequence number, for the next page
	After                                       int64 // a sequence number, for following
	Limit                                       int
}

// AuditList is the trail, newest first, or oldest first after After, with names from People.
func (s *Store) AuditList(limit int, before int64) ([]Audit, error) {
	return s.Audits(AuditFilter{Limit: limit, Before: before})
}

func (s *Store) Audits(f AuditFilter) ([]Audit, error) {
	where, args := []string{"1 = 1"}, []any{}
	add := func(clause string, value any) {
		where = append(where, clause)
		args = append(args, value)
	}
	if f.Kind != "" {
		add("t.kind = ?", f.Kind)
	}
	if f.Action != "" {
		add("t.action = ?", f.Action)
	}
	if f.Person != "" {
		add("t.person = ?", f.Person)
	}
	if f.Result != "" {
		add("t.result = ?", f.Result)
	}
	if f.Source != "" {
		add("t.source = ?", f.Source)
	}
	if f.Since != "" {
		add("t.at >= ?", f.Since)
	}
	order := "DESC"
	if f.After > 0 {
		add("t.seq > ?", f.After)
		order = "ASC"
	} else if f.Before > 0 {
		add("t.seq < ?", f.Before)
	}
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	rows, err := s.db.Query(`SELECT t.seq, t.boot_id, t.at, t.kind, t.actor, t.origin, t.source, t.way, t.action, t.target,
		t.person, t.device, t.session, t.app, t.result, t.count, COALESCE(pa.display_name, ''), COALESCE(pp.display_name, '')
		FROM trail t
		LEFT JOIN people pa ON t.actor = 'person:' || pa.uid
		LEFT JOIN people pp ON t.person = pp.uid
		WHERE `+strings.Join(where, " AND ")+` ORDER BY t.seq `+order+` LIMIT ?`, append(args, f.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Audit{}
	for rows.Next() {
		var a Audit
		if err := rows.Scan(&a.Seq, &a.BootID, &a.At, &a.Kind, &a.Actor, &a.Origin, &a.Source, &a.Way, &a.Action, &a.Target,
			&a.Person, &a.Device, &a.Session, &a.App, &a.Result, &a.Count, &a.ActorName, &a.PersonName); err != nil {
			return nil, err
		}
		if strings.HasPrefix(a.Actor, "person:") && a.ActorName == "" {
			a.ActorName = RemovedPerson
		}
		if a.Person != "" && a.PersonName == "" {
			a.PersonName = RemovedPerson
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// RemovedPerson is what the trail calls someone who's gone.
const RemovedPerson = "A removed person"

// Snapshot writes a copy of the database to path as it is now, for the backup job's backup (docs/console.md, Backups).
// Work that was open then is marked so in the copy, so that a restore doesn't show it as still going; the backup's own
// job as done, as a unit restored from it is proof it was.
func (s *Store) Snapshot(path string, job int64) error {
	os.Remove(path)
	if _, err := s.db.Exec(`VACUUM INTO ?`, path); err != nil {
		return err
	}
	copied, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(DELETE)")
	if err != nil {
		return err
	}
	defer copied.Close()
	if _, err := copied.Exec(`UPDATE jobs SET state = 'succeeded', result = 'this backup' WHERE id = ?`, job); err != nil {
		return err
	}
	// Sign-ins never go in a backup, so a device signed out since can't come back with a restore (patai_docs
	// notes/people.md, 7), nor apps' refresh tokens, which are the sessions' (notes/app-sign-in.md, Security). The
	// copy's connection has no foreign keys, so how each signed in goes by hand: left, it would meet a new session's id
	// after a restore.
	for _, q := range []string{`DELETE FROM oidc_refresh`, `DELETE FROM session_steps`, `DELETE FROM sessions`} {
		if _, err := copied.Exec(q); err != nil {
			return err
		}
	}
	_, err = copied.Exec(`UPDATE jobs SET state = 'failed', result = 'open when a backup was made' WHERE state IN ('queued', 'running')`)
	return err
}

// Meta is a value the console keeps for itself, or "" if there's none.
func (s *Store) Meta(key string) (string, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
