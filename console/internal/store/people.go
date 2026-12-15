package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Person is someone on the node: an owner or a member (patai_docs notes/people.md). Their account is a row of users,
// with the login name and password, and one of people, with the id apps know them by and the name apps call them.
type Person struct {
	ID           int64    `json:"-"`
	UID          string   `json:"id"`
	Username     string   `json:"username"`
	Name         string   `json:"name"`
	Role         string   `json:"role"`
	Apps         []string `json:"apps"`
	MustChange   bool     `json:"must_change_password"`
	CreatedAt    string   `json:"created_at"`
	LastSeen     *string  `json:"last_seen"`
	PasswordHash string   `json:"-"`
}

// Roles a person can have.
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

// NewUID is a person's id: a random UUID.
func NewUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// everyoneIsAPerson gives each account an id and a name if it has none, as one made by claim in a release before people
// had them. It runs at every start; there's nothing to do once each has one.
func (s *Store) everyoneIsAPerson() error {
	rows, err := s.db.Query(`SELECT id, name FROM users WHERE id NOT IN (SELECT user_id FROM people)`)
	if err != nil {
		return err
	}
	type missing struct {
		id   int64
		name string
	}
	var list []missing
	for rows.Next() {
		var m missing
		if err := rows.Scan(&m.id, &m.name); err != nil {
			rows.Close()
			return err
		}
		list = append(list, m)
	}
	rows.Close()
	for _, m := range list {
		if _, err := s.db.Exec(`INSERT INTO people (user_id, uid, display_name) VALUES (?, ?, ?)`, m.id, NewUID(), m.name); err != nil {
			return err
		}
	}
	return nil
}

const personColumns = `u.id, p.uid, u.name, p.display_name, u.role, p.must_change, u.created_at, u.password_hash,
	(SELECT MAX(used_at) FROM sessions s WHERE s.user_id = u.id),
	(SELECT COALESCE(group_concat(app, ','), '') FROM person_apps a WHERE a.user_id = u.id)`

func scanPerson(row interface{ Scan(...any) error }) (Person, error) {
	var p Person
	var must int
	var seen sql.NullString
	var apps string
	err := row.Scan(&p.ID, &p.UID, &p.Username, &p.Name, &p.Role, &must, &p.CreatedAt, &p.PasswordHash, &seen, &apps)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	p.MustChange = must != 0
	if seen.Valid {
		p.LastSeen = &seen.String
	}
	p.Apps = splitList(apps)
	return p, err
}

func splitList(s string) []string {
	list := []string{}
	for _, item := range strings.Split(s, ",") {
		if item != "" && !slices.Contains(list, item) {
			list = append(list, item)
		}
	}
	slices.Sort(list)
	return list
}

func (s *Store) personWhere(where string, arg any) (Person, error) {
	return scanPerson(s.db.QueryRow(`SELECT `+personColumns+` FROM users u JOIN people p ON p.user_id = u.id WHERE `+where, arg))
}

func (s *Store) PersonByUsername(username string) (Person, error) {
	return s.personWhere("u.name = ?", strings.ToLower(username))
}

func (s *Store) PersonByUID(uid string) (Person, error) { return s.personWhere("p.uid = ?", uid) }

func (s *Store) PersonByID(id int64) (Person, error) { return s.personWhere("u.id = ?", id) }

// People is everyone, owners first, then by name.
func (s *Store) People() ([]Person, error) {
	rows, err := s.db.Query(`SELECT ` + personColumns + ` FROM users u JOIN people p ON p.user_id = u.id
		ORDER BY u.role = 'owner' DESC, p.display_name COLLATE NOCASE, u.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Person{}
	for rows.Next() {
		p, err := scanPerson(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// Has says whether a person may use an app: an owner has every one.
func (p Person) Has(app string) bool { return p.Role == RoleOwner || slices.Contains(p.Apps, app) }

// NewPerson is what an owner gives for someone they add.
type NewPerson struct {
	Username   string
	Name       string
	Role       string
	Apps       []string
	MustChange bool
}

func insertPerson(tx *sql.Tx, n NewPerson, passwordHash string) (int64, string, error) {
	res, err := tx.Exec(`INSERT INTO users (name, role, password_hash, created_at) VALUES (?, ?, ?, ?)`,
		strings.ToLower(n.Username), n.Role, passwordHash, now())
	if err != nil {
		return 0, "", uniqueErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, "", err
	}
	uid := NewUID()
	name := n.Name
	if name == "" {
		name = n.Username
	}
	must := 0
	if n.MustChange {
		must = 1
	}
	if _, err := tx.Exec(`INSERT INTO people (user_id, uid, display_name, must_change) VALUES (?, ?, ?, ?)`,
		id, uid, name, must); err != nil {
		return 0, "", err
	}
	return id, uid, setApps(tx, id, n.Apps)
}

func setApps(tx *sql.Tx, id int64, apps []string) error {
	if _, err := tx.Exec(`DELETE FROM person_apps WHERE user_id = ?`, id); err != nil {
		return err
	}
	for _, app := range splitList(strings.Join(apps, ",")) {
		if _, err := tx.Exec(`INSERT INTO person_apps (user_id, app) VALUES (?, ?)`, id, app); err != nil {
			return err
		}
	}
	return nil
}

// AddPerson makes someone's account, with the entry that says so.
func (s *Store) AddPerson(n NewPerson, passwordHash string, a Audit) (Person, error) {
	var id int64
	err := s.tx(func(tx *sql.Tx) error {
		var uid string
		var err error
		id, uid, err = insertPerson(tx, n, passwordHash)
		if err != nil {
			return err
		}
		a.Person = uid
		return addAudit(tx, a)
	})
	if err != nil {
		return Person{}, err
	}
	return s.PersonByID(id)
}

func owners(tx *sql.Tx) (int, error) {
	var n int
	err := tx.QueryRow(`SELECT count(*) FROM users WHERE role = 'owner'`).Scan(&n)
	return n, err
}

// change runs fn on a person's row in a transaction with its entry, which is about them.
func (s *Store) change(uid string, a Audit, fn func(tx *sql.Tx, id int64, role string) error) (Person, error) {
	var id int64
	err := s.tx(func(tx *sql.Tx) error {
		var role string
		err := tx.QueryRow(`SELECT u.id, u.role FROM users u JOIN people p ON p.user_id = u.id WHERE p.uid = ?`, uid).Scan(&id, &role)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := fn(tx, id, role); err != nil {
			return err
		}
		a.Person = uid
		return addAudit(tx, a)
	})
	if err != nil {
		return Person{}, err
	}
	return s.PersonByID(id)
}

// SetRole makes someone an owner or a member. There's always an owner.
func (s *Store) SetRole(uid, role string, a Audit) (Person, error) {
	return s.change(uid, a, func(tx *sql.Tx, id int64, was string) error {
		if was == RoleOwner && role != RoleOwner {
			if n, err := owners(tx); err != nil {
				return err
			} else if n <= 1 {
				return ErrLastOwner
			}
		}
		if role != RoleOwner {
			if _, err := tx.Exec(`DELETE FROM recovery_codes WHERE user_id = ?`, id); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE users SET role = ? WHERE id = ?`, role, id)
		return err
	})
}

// SetApps gives someone the apps they may use.
func (s *Store) SetApps(uid string, apps []string, a Audit) (Person, error) {
	return s.change(uid, a, func(tx *sql.Tx, id int64, _ string) error { return setApps(tx, id, apps) })
}

// Rename changes what apps call someone.
func (s *Store) Rename(uid, name string, a Audit) (Person, error) {
	return s.change(uid, a, func(tx *sql.Tx, id int64, _ string) error {
		_, err := tx.Exec(`UPDATE people SET display_name = ? WHERE user_id = ?`, name, id)
		return err
	})
}

// ResetPassword is an owner's: a password made for them, which they change at their next sign-in, and every session of
// theirs ended. It returns those sessions' hashes, for what's held open on them.
func (s *Store) ResetPassword(uid, passwordHash string, a Audit) (Person, []string, error) {
	var ended []string
	p, err := s.change(uid, a, func(tx *sql.Tx, id int64, _ string) error {
		if _, err := tx.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE people SET must_change = 1 WHERE user_id = ?`, id); err != nil {
			return err
		}
		var err error
		ended, err = deleteSessions(tx, id, "")
		return err
	})
	return p, ended, err
}

// RemovePerson takes someone off the node, with their sessions and recovery codes, and their name off their AI use
// (forgetUse), and gives the sessions' hashes. Not the last owner.
func (s *Store) RemovePerson(uid string, a Audit) ([]string, error) {
	var ended []string
	err := s.tx(func(tx *sql.Tx) error {
		var id int64
		var role string
		err := tx.QueryRow(`SELECT u.id, u.role FROM users u JOIN people p ON p.user_id = u.id WHERE p.uid = ?`, uid).Scan(&id, &role)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if role == RoleOwner {
			if n, err := owners(tx); err != nil {
				return err
			} else if n <= 1 {
				return ErrLastOwner
			}
		}
		if ended, err = deleteSessions(tx, id, ""); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM users WHERE id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM meta WHERE key = ?`, "codes:"+uid); err != nil {
			return err
		}
		if err := forgetUse(tx, uid); err != nil {
			return err
		}
		a.Person = uid
		return addAudit(tx, a)
	})
	return ended, err
}

// SetRecoveryCodes replaces an owner's recovery codes.
func (s *Store) SetRecoveryCodes(id int64, hashes []string) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM recovery_codes WHERE user_id = ?`, id); err != nil {
			return err
		}
		for _, h := range hashes {
			if _, err := tx.Exec(`INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)`, id, h); err != nil {
				return err
			}
		}
		return nil
	})
}

// HadRecoveryCodes says whether an owner was ever given codes: meta keeps who was, so one who used them all isn't given
// more at a sign-in.
func (s *Store) HadRecoveryCodes(uid string) bool {
	v, _ := s.Meta("codes:" + uid)
	return v != ""
}

func (s *Store) MarkRecoveryCodes(uid string) error { return s.SetMeta("codes:"+uid, now()) }

// Session is a sign-in: a browser at one of the node's names, or a phone (patai_docs notes/people.md, 3). Only its
// token's hash is kept.
type Session struct {
	ID      int64    `json:"id"`
	Hash    string   `json:"-"`
	UserID  int64    `json:"-"`
	Kind    string   `json:"kind"` // browser or phone
	Device  string   `json:"device"`
	Address string   `json:"address"`
	Way     string   `json:"way"`
	Apps    []string `json:"apps"`
	Setup   bool     `json:"-"` // made by a set-up code: its person chooses a password without the old one
	// How it was signed in: password, password and code, password and recovery code, passkey, recovery code, recovery
	// code and code, recovery codes, claim, connect code or set-up code.
	How       string `json:"how"`
	CreatedAt string `json:"created_at"`
	UsedAt    string `json:"used_at"`
}

// SessionLife is how long a session lasts unused.
const SessionLife = 30 * 24 * time.Hour

const sessionColumns = `id, token_hash, user_id, kind, device, address, way, apps, setup, created_at, used_at,
	COALESCE((SELECT how FROM session_steps WHERE session_id = sessions.id), '')`

func scanSession(row interface{ Scan(...any) error }) (Session, error) {
	var se Session
	var apps string
	var setup int
	err := row.Scan(&se.ID, &se.Hash, &se.UserID, &se.Kind, &se.Device, &se.Address, &se.Way, &apps, &setup, &se.CreatedAt,
		&se.UsedAt, &se.How)
	if errors.Is(err, sql.ErrNoRows) {
		return se, ErrNotFound
	}
	se.Apps = splitList(apps)
	se.Setup = setup != 0
	return se, err
}

// CreateSession keeps a new sign-in, with its entry.
func (s *Store) CreateSession(se Session, a Audit) (Session, error) {
	err := s.tx(func(tx *sql.Tx) error {
		at := now()
		setup := 0
		if se.Setup {
			setup = 1
		}
		res, err := tx.Exec(`INSERT INTO sessions (token_hash, user_id, kind, device, address, way, apps, setup, created_at,
			used_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, se.Hash, se.UserID, se.Kind, se.Device, se.Address, se.Way,
			strings.Join(se.Apps, ","), setup, at, at)
		if err != nil {
			return err
		}
		se.ID, err = res.LastInsertId()
		se.CreatedAt, se.UsedAt = at, at
		if err != nil {
			return err
		}
		if se.How != "" {
			if _, err := tx.Exec(`INSERT INTO session_steps (session_id, how) VALUES (?, ?)`, se.ID, se.How); err != nil {
				return err
			}
		}
		return addAudit(tx, a)
	})
	return se, err
}

func (s *Store) SessionByHash(hash string) (Session, error) {
	return scanSession(s.db.QueryRow(`SELECT `+sessionColumns+` FROM sessions WHERE token_hash = ?`, hash))
}

// SessionBySID is one of the node's sessions by its short id, as apps know it, or ErrNotFound. Sessions keep only
// their token's hash, so each one's short id is worked out: a node has a household's few.
func (s *Store) SessionBySID(sid string) (Session, error) {
	rows, err := s.db.Query(`SELECT token_hash FROM sessions`)
	if err != nil {
		return Session{}, err
	}
	var found string
	for rows.Next() {
		var hash string
		if err := rows.Scan(&hash); err != nil {
			rows.Close()
			return Session{}, err
		}
		if ShortID(hash) == sid {
			found = hash
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Session{}, err
	}
	if found == "" {
		return Session{}, ErrNotFound
	}
	return s.SessionByHash(found)
}

// SessionsOf is someone's sessions, the one used last first.
func (s *Store) SessionsOf(userID int64) ([]Session, error) {
	rows, err := s.db.Query(`SELECT `+sessionColumns+` FROM sessions WHERE user_id = ? ORDER BY used_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Session{}
	for rows.Next() {
		se, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, se)
	}
	return list, rows.Err()
}

// Touch is when sessions were last used, and the apps they were used for, kept now and then rather than at each
// request, so the eMMC sees few writes.
type Touch struct {
	UsedAt string
	Apps   []string
}

func (s *Store) TouchSessions(touched map[string]Touch) error {
	return s.tx(func(tx *sql.Tx) error {
		for hash, t := range touched {
			var apps string
			err := tx.QueryRow(`SELECT apps FROM sessions WHERE token_hash = ?`, hash).Scan(&apps)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE sessions SET used_at = MAX(used_at, ?), apps = ? WHERE token_hash = ?`, t.UsedAt,
				strings.Join(splitList(apps+","+strings.Join(t.Apps, ",")), ","), hash); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetupDone says a set-up code's session has chosen its password.
func (s *Store) SetupDone(hash string) error {
	_, err := s.db.Exec(`UPDATE sessions SET setup = 0 WHERE token_hash = ?`, hash)
	return err
}

func deleteSessions(tx *sql.Tx, userID int64, keep string) ([]string, error) {
	rows, err := tx.Query(`SELECT token_hash FROM sessions WHERE user_id = ? AND token_hash != ?`, userID, keep)
	if err != nil {
		return nil, err
	}
	var hashes []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			rows.Close()
			return nil, err
		}
		hashes = append(hashes, h)
	}
	rows.Close()
	_, err = tx.Exec(`DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`, userID, keep)
	return hashes, err
}

// EndSession ends one sign-in, with its entry.
func (s *Store) EndSession(hash string, a Audit) error {
	return s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`DELETE FROM sessions WHERE token_hash = ?`, hash)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return addAudit(tx, a)
	})
}

// EndSessionByID ends one of someone's sign-ins by its id, as Devices names it, and gives its hash.
func (s *Store) EndSessionByID(userID, id int64, a Audit) (string, error) {
	var hash string
	err := s.tx(func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT token_hash FROM sessions WHERE id = ? AND user_id = ?`, id, userID).Scan(&hash)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM sessions WHERE id = ?`, id); err != nil {
			return err
		}
		return addAudit(tx, a)
	})
	return hash, err
}

// EndSessionsOf ends someone's sign-ins but keep, with one entry, and gives their hashes.
func (s *Store) EndSessionsOf(userID int64, keep string, a Audit) ([]string, error) {
	var ended []string
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		if ended, err = deleteSessions(tx, userID, keep); err != nil {
			return err
		}
		return addAudit(tx, a)
	})
	return ended, err
}

// EndStaleSessions ends those unused for SessionLife by the clock, which a caller trusts, and gives their hashes.
func (s *Store) EndStaleSessions(at time.Time, bootID string) ([]string, error) {
	cutoff := at.UTC().Add(-SessionLife).Format(time.RFC3339)
	var ended []string
	err := s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT s.token_hash, p.uid, s.device, s.kind FROM sessions s JOIN people p ON p.user_id = s.user_id
			WHERE s.used_at < ?`, cutoff)
		if err != nil {
			return err
		}
		type stale struct{ hash, uid, device, kind string }
		var list []stale
		for rows.Next() {
			var st stale
			if err := rows.Scan(&st.hash, &st.uid, &st.device, &st.kind); err != nil {
				rows.Close()
				return err
			}
			list = append(list, st)
		}
		rows.Close()
		for _, st := range list {
			if _, err := tx.Exec(`DELETE FROM sessions WHERE token_hash = ?`, st.hash); err != nil {
				return err
			}
			if err := addAudit(tx, Audit{BootID: bootID, Kind: KindAccount, Actor: "node", Origin: "local", Source: "unit",
				Way: "unit", Action: "sign-out", Target: "unused 30 days", Person: st.uid, Device: st.device,
				Session: ShortID(st.hash), Result: "ok"}); err != nil {
				return err
			}
			ended = append(ended, st.hash)
		}
		return nil
	})
	return ended, err
}

// ShortID names a session in the trail and to apps without being it: part of a hash of its hash.
func ShortID(hash string) string {
	sum := sha256.Sum256([]byte("session:" + hash))
	return hex.EncodeToString(sum[:6])
}
