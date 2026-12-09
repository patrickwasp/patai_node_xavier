package store

import (
	"database/sql"
	"errors"
	"time"
)

// Two-step sign-in (patai_docs notes/two-step.md): a person's authenticator app, their passkeys, and what owners
// require. The authenticator's secret is kept sealed with the node's own key (internal/sealing), so a backup alone
// doesn't hold it; passkeys are public keys.

// Authenticator is a person's authenticator app: its secret, and a new one waiting for its first code, both sealed;
// since when it's been on; the last code's step, so each code works once; the clock's offset, while the node's clock
// isn't synced (RFC 6238, resynchronisation); and whether a recovery code took a code's place since it was set up.
type Authenticator struct {
	Secret    string
	Pending   string
	OnSince   string
	LastStep  int64
	Offset    int64
	Recovered bool
}

// On is whether it's in use: set up, and its first code typed.
func (a Authenticator) On() bool { return a.OnSince != "" && a.Secret != "" }

// AuthenticatorOf is a person's, or ErrNotFound for someone without one.
func (s *Store) AuthenticatorOf(userID int64) (Authenticator, error) {
	var a Authenticator
	var since sql.NullString
	var recovered int
	err := s.db.QueryRow(`SELECT secret, pending, on_since, last_step, offset_steps, recovered FROM authenticators
		WHERE user_id = ?`, userID).Scan(&a.Secret, &a.Pending, &since, &a.LastStep, &a.Offset, &recovered)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	a.OnSince, a.Recovered = since.String, recovered != 0
	return a, err
}

// HasAuthenticator says whether a person's authenticator is on.
func (s *Store) HasAuthenticator(userID int64) bool {
	a, err := s.AuthenticatorOf(userID)
	return err == nil && a.On()
}

// StartAuthenticator keeps a new secret, sealed, until its first code turns it on. One that's on stays on meanwhile.
func (s *Store) StartAuthenticator(userID int64, sealed string) error {
	_, err := s.db.Exec(`INSERT INTO authenticators (user_id, secret, pending, on_since, last_step, offset_steps, recovered)
		VALUES (?, '', ?, NULL, 0, 0, 0) ON CONFLICT (user_id) DO UPDATE SET pending = excluded.pending`, userID, sealed)
	return err
}

// ConfirmAuthenticator turns the waiting secret on with its first code's step, and keeps recovery codes for someone
// who had none.
func (s *Store) ConfirmAuthenticator(userID int64, uid string, step int64, codeHashes []string, a Audit) error {
	return s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE authenticators SET secret = pending, pending = '', on_since = ?, last_step = ?,
			offset_steps = 0, recovered = 0 WHERE user_id = ? AND pending != ''`, now(), step, userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if len(codeHashes) > 0 {
			if _, err := tx.Exec(`DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
				return err
			}
			for _, h := range codeHashes {
				if _, err := tx.Exec(`INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)`, userID, h); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(`INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET
				value = excluded.value`, "codes:"+uid, now()); err != nil {
				return err
			}
		}
		return addAudit(tx, a)
	})
}

// UseStep spends a code's step: only one later than the last used works, so a code works once. offset is the clock's,
// kept while the node's clock isn't synced.
func (s *Store) UseStep(userID, step, offset int64) (bool, error) {
	res, err := s.db.Exec(`UPDATE authenticators SET last_step = ?, offset_steps = ? WHERE user_id = ? AND last_step < ?
		AND on_since IS NOT NULL`, step, offset, userID, step)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// TurnOffAuthenticator takes a person's authenticator away, with its entry. A member's recovery codes go with it, and
// their wrong codes: those came with the authenticator, and turning it on again gives new ones. An owner's stay, as
// their way back in.
func (s *Store) TurnOffAuthenticator(p Person, a Audit) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM authenticators WHERE user_id = ?`, p.ID); err != nil {
			return err
		}
		if p.Role != RoleOwner {
			for _, q := range []string{`DELETE FROM recovery_codes WHERE user_id = ?`, `DELETE FROM wrong_codes WHERE user_id = ?`} {
				if _, err := tx.Exec(q, p.ID); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(`DELETE FROM meta WHERE key = ?`, "codes:"+p.UID); err != nil {
				return err
			}
		}
		return addAudit(tx, a)
	})
}

// UseRecoveryCode spends one of a person's recovery codes in a code's place, and notes it, so Account asks them to
// set their authenticator up again.
func (s *Store) UseRecoveryCode(userID int64, codeHash string, a Audit) error {
	return s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, userID, codeHash)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if _, err := tx.Exec(`UPDATE authenticators SET recovered = 1 WHERE user_id = ?`, userID); err != nil {
			return err
		}
		return addAudit(tx, a)
	})
}

// Wrong codes are counted for each person, not each address: whoever has the password can try from anywhere. A few
// are free, then a wait that doubles up to an hour. Only a right code or a recovery code clears the count.
const (
	freeCodes = 5
	codeWait  = 5 * time.Second
	codeMax   = time.Hour
)

// CodeWait is when a person may next try a code; the zero time if now.
func (s *Store) CodeWait(userID int64) (time.Time, error) {
	var until string
	err := s.db.QueryRow(`SELECT wait_until FROM wrong_codes WHERE user_id = ?`, userID).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) || until == "" {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	at, _ := time.Parse(time.RFC3339, until)
	return at, nil
}

// UnseenWrongCodes is how many wrong codes came since the person last signed in with a right one.
func (s *Store) UnseenWrongCodes(userID int64) (int, error) {
	var unseen int
	err := s.db.QueryRow(`SELECT unseen FROM wrong_codes WHERE user_id = ?`, userID).Scan(&unseen)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return unseen, err
}

// WrongCode counts a wrong code, and gives the time the next may be tried.
func (s *Store) WrongCode(userID int64) (time.Time, error) {
	var until time.Time
	err := s.tx(func(tx *sql.Tx) error {
		var fails int
		err := tx.QueryRow(`SELECT fails FROM wrong_codes WHERE user_id = ?`, userID).Scan(&fails)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		fails++
		if fails >= freeCodes {
			wait := codeWait << (fails - freeCodes)
			if wait > codeMax || wait <= 0 {
				wait = codeMax
			}
			until = time.Now().UTC().Add(wait).Truncate(time.Second)
		}
		at := ""
		if !until.IsZero() {
			at = until.Format(time.RFC3339)
		}
		_, err = tx.Exec(`INSERT INTO wrong_codes (user_id, fails, wait_until, unseen) VALUES (?, ?, ?, 1)
			ON CONFLICT (user_id) DO UPDATE SET fails = excluded.fails, wait_until = excluded.wait_until,
			unseen = unseen + 1`, userID, fails, at)
		return err
	})
	return until, err
}

// RightCode clears the count after a right code, or a recovery code, and gives how many wrong codes came since the
// person last signed in, to tell them.
func (s *Store) RightCode(userID int64) (int, error) {
	var unseen int
	err := s.tx(func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT unseen FROM wrong_codes WHERE user_id = ?`, userID).Scan(&unseen)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(`DELETE FROM wrong_codes WHERE user_id = ?`, userID)
		return err
	})
	return unseen, err
}

// Who owners require two-step sign-in of: nobody, owners, or everyone.
const (
	RequireOff      = "off"
	RequireOwners   = "owners"
	RequireEveryone = "everyone"
)

// TwoStepRequired is what owners require: off until they choose.
func (s *Store) TwoStepRequired() string {
	v, _ := s.Meta("two_step_required")
	if v == RequireOwners || v == RequireEveryone {
		return v
	}
	return RequireOff
}

// RequiredOf says whether two-step sign-in is required of someone with a role.
func RequiredOf(level, role string) bool {
	return level == RequireEveryone || level == RequireOwners && role == RoleOwner
}

// SetTwoStepRequired keeps what owners require, with its entry.
func (s *Store) SetTwoStepRequired(level string, a Audit) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO meta (key, value) VALUES ('two_step_required', ?) ON CONFLICT (key) DO UPDATE
			SET value = excluded.value`, level); err != nil {
			return err
		}
		return addAudit(tx, a)
	})
}

// ResetTwoStep is an owner's reset of someone's: their authenticator, passkeys and recovery codes go, and their
// sessions end. It gives the sessions' hashes.
func (s *Store) ResetTwoStep(userID int64, uid string, a Audit) ([]string, error) {
	var ended []string
	err := s.tx(func(tx *sql.Tx) error {
		for _, q := range []string{`DELETE FROM authenticators WHERE user_id = ?`, `DELETE FROM passkeys WHERE user_id = ?`,
			`DELETE FROM recovery_codes WHERE user_id = ?`, `DELETE FROM wrong_codes WHERE user_id = ?`} {
			if _, err := tx.Exec(q, userID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM meta WHERE key = ?`, "codes:"+uid); err != nil {
			return err
		}
		var err error
		if ended, err = deleteSessions(tx, userID, ""); err != nil {
			return err
		}
		return addAudit(tx, a)
	})
	return ended, err
}

// Passkey is one of a person's passkeys: the name it works at (its relying party), the device's own words for itself,
// and the credential as the WebAuthn library keeps it, its public key and signature count among it.
type Passkey struct {
	ID           int64   `json:"id"`
	UserID       int64   `json:"-"`
	CredentialID string  `json:"-"`
	Name         string  `json:"name"`
	Credential   string  `json:"-"`
	Device       string  `json:"device"`
	CreatedAt    string  `json:"created_at"`
	UsedAt       *string `json:"used_at"`
}

const passkeyColumns = `id, user_id, credential_id, rp_id, credential, device, created_at, used_at`

func scanPasskey(row interface{ Scan(...any) error }) (Passkey, error) {
	var p Passkey
	var used sql.NullString
	err := row.Scan(&p.ID, &p.UserID, &p.CredentialID, &p.Name, &p.Credential, &p.Device, &p.CreatedAt, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if used.Valid {
		p.UsedAt = &used.String
	}
	return p, err
}

// AddPasskey keeps a new passkey, with its entry.
func (s *Store) AddPasskey(p Passkey, a Audit) (Passkey, error) {
	err := s.tx(func(tx *sql.Tx) error {
		p.CreatedAt = now()
		res, err := tx.Exec(`INSERT INTO passkeys (user_id, credential_id, rp_id, credential, device, created_at)
			VALUES (?, ?, ?, ?, ?, ?)`, p.UserID, p.CredentialID, p.Name, p.Credential, p.Device, p.CreatedAt)
		if err != nil {
			return uniqueErr(err)
		}
		p.ID, _ = res.LastInsertId()
		return addAudit(tx, a)
	})
	return p, err
}

// PasskeysOf is a person's passkeys, the newest first.
func (s *Store) PasskeysOf(userID int64) ([]Passkey, error) {
	rows, err := s.db.Query(`SELECT `+passkeyColumns+` FROM passkeys WHERE user_id = ? ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Passkey{}
	for rows.Next() {
		p, err := scanPasskey(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// PasskeyByCredential is the passkey with a credential id, at a name.
func (s *Store) PasskeyByCredential(credentialID, name string) (Passkey, error) {
	return scanPasskey(s.db.QueryRow(`SELECT `+passkeyColumns+` FROM passkeys WHERE credential_id = ? AND rp_id = ?`,
		credentialID, name))
}

// UsePasskey keeps a passkey's credential as its last sign-in left it, its signature count among it.
func (s *Store) UsePasskey(id int64, credential string) error {
	_, err := s.db.Exec(`UPDATE passkeys SET credential = ?, used_at = ? WHERE id = ?`, credential, now(), id)
	return err
}

// RemovePasskey takes one of a person's passkeys away, with its entry.
func (s *Store) RemovePasskey(userID, id int64, a Audit) error {
	return s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`DELETE FROM passkeys WHERE id = ? AND user_id = ?`, id, userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return addAudit(tx, a)
	})
}
