package store

import (
	"database/sql"
	"errors"
	"strings"
)

type User struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	CreatedAt    string `json:"created_at"`
	PasswordHash string `json:"-"`
}

func uniqueErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrExists
	}
	return err
}

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Name, &u.Role, &u.CreatedAt, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

const userColumns = `id, name, role, created_at, password_hash`

// HasOwner is what "claimed" means: a unit with no owner in a readable store can be claimed only if
// it also holds a claim code, so missing state never looks like a new unit.
func (s *Store) HasOwner() (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM users WHERE role = 'owner'`).Scan(&n)
	return n > 0, err
}

// Claim creates the first owner and their recovery codes, in one transaction with the audit line.
func (s *Store) Claim(name, passwordHash string, recovery []string, a Audit) (User, error) {
	var u User
	err := s.tx(func(tx *sql.Tx) error {
		n, err := owners(tx)
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrClaimed
		}
		id, uid, err := insertPerson(tx, NewPerson{Username: name, Name: name, Role: RoleOwner}, passwordHash)
		if err != nil {
			return err
		}
		for _, code := range recovery {
			if _, err := tx.Exec(`INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)`, id, code); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO meta (key, value) VALUES (?, ?)`, "codes:"+uid, now()); err != nil {
			return err
		}
		u = User{ID: id, Name: strings.ToLower(name), Role: RoleOwner}
		a.Actor, a.Person = "person:"+uid, uid
		return addAudit(tx, a)
	})
	return u, err
}

func (s *Store) UserByName(name string) (User, error) {
	return scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE name = ?`, strings.ToLower(name)))
}

func (s *Store) UserByID(id int64) (User, error) {
	return scanUser(s.db.QueryRow(`SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

// SetPassword is a person's own new password, which they no longer have to change.
func (s *Store) SetPassword(id int64, passwordHash string, a Audit) error {
	return s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(`UPDATE people SET must_change = 0 WHERE user_id = ?`, id); err != nil {
			return err
		}
		return addAudit(tx, a)
	})
}

// HasRecoveryCode says whether a code is one of a person's, without spending it.
func (s *Store) HasRecoveryCode(userID int64, codeHash string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, userID, codeHash).Scan(&n)
	return n > 0, err
}

// Recover uses up a person's recovery codes, one, or two for someone whose authenticator is on and out of reach, and
// sets a new password, or changes nothing. Two mark the authenticator, as a recovery code in a code's place does, so
// Account asks them to set it up again.
func (s *Store) Recover(name string, codeHashes []string, passwordHash string, a Audit) (User, error) {
	var u User
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		u, err = scanUser(tx.QueryRow(`SELECT `+userColumns+` FROM users WHERE name = ?`, strings.ToLower(name)))
		if err != nil {
			return err
		}
		for _, codeHash := range codeHashes {
			res, err := tx.Exec(`DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, u.ID, codeHash)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFound
			}
		}
		if len(codeHashes) > 1 {
			if _, err := tx.Exec(`UPDATE authenticators SET recovered = 1 WHERE user_id = ?`, u.ID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, u.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE people SET must_change = 0 WHERE user_id = ?`, u.ID); err != nil {
			return err
		}
		if _, err := deleteSessions(tx, u.ID, ""); err != nil {
			return err
		}
		return addAudit(tx, a)
	})
	return u, err
}

func (s *Store) RecoveryCodesLeft(id int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM recovery_codes WHERE user_id = ?`, id).Scan(&n)
	return n, err
}
