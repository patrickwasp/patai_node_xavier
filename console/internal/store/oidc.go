package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"patai/console/internal/provider"
)

// The node's OpenID provider's refresh tokens (patai_docs notes/app-sign-in.md, 2), by their SHA-256. Each belongs to
// the node's session that signed its person in, and goes when that session does, by the foreign key, however it ends.
// A used one is kept, marked, until its chain goes, so using it again is seen and ends the chain.

// AddRefresh keeps a refresh token's hash and what it stands for.
func (s *Store) AddRefresh(hash string, g provider.Grant) error {
	_, err := s.db.Exec(`INSERT INTO oidc_refresh (token_hash, chain, client, user_id, session_id, scopes, auth_time, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, hash, g.Chain, g.ClientID, g.UserID, g.SessionID, strings.Join(g.Scopes, " "),
		g.AuthTime.Unix(), now())
	return err
}

func scanGrant(row interface{ Scan(...any) error }) (provider.Grant, bool, error) {
	var g provider.Grant
	var scopes string
	var at int64
	var used bool
	err := row.Scan(&g.Chain, &g.ClientID, &g.UserID, &g.SessionID, &scopes, &at, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return g, false, ErrNotFound
	}
	g.Scopes = strings.Fields(scopes)
	g.AuthTime = time.Unix(at, 0)
	return g, used, err
}

const grantColumns = `chain, client, user_id, session_id, scopes, auth_time, used`

// UseRefresh takes a refresh token once. One already used ends its whole chain.
func (s *Store) UseRefresh(hash string) (provider.Grant, error) {
	var g provider.Grant
	var used bool
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		g, used, err = scanGrant(tx.QueryRow(`SELECT `+grantColumns+` FROM oidc_refresh WHERE token_hash = ?`, hash))
		if err != nil {
			return err
		}
		if used {
			// Ended for good, so the error comes after the commit.
			_, err := tx.Exec(`DELETE FROM oidc_refresh WHERE chain = ?`, g.Chain)
			return err
		}
		_, err = tx.Exec(`UPDATE oidc_refresh SET used = 1 WHERE token_hash = ?`, hash)
		return err
	})
	switch {
	case errors.Is(err, ErrNotFound):
		return g, provider.ErrNotFound
	case err == nil && used:
		return g, provider.ErrReused
	}
	return g, err
}

// RefreshByHash is what an unused refresh token stands for.
func (s *Store) RefreshByHash(hash string) (provider.Grant, error) {
	g, used, err := scanGrant(s.db.QueryRow(`SELECT `+grantColumns+` FROM oidc_refresh WHERE token_hash = ?`, hash))
	if errors.Is(err, ErrNotFound) || err == nil && used {
		return g, provider.ErrNotFound
	}
	return g, err
}

// DeleteRefreshChain ends a refresh token and those made from it.
func (s *Store) DeleteRefreshChain(chain string) error {
	_, err := s.db.Exec(`DELETE FROM oidc_refresh WHERE chain = ?`, chain)
	return err
}

// DeleteRefreshFor ends someone's refresh tokens for one app, or every app if client is "": their app was taken away.
func (s *Store) DeleteRefreshFor(userID int64, client string) error {
	_, err := s.db.Exec(`DELETE FROM oidc_refresh WHERE user_id = ? AND (? = '' OR client = ?)`, userID, client, client)
	return err
}

// SessionStarted is when one of the node's sessions signed its person in.
func (s *Store) SessionStarted(id int64) (time.Time, error) {
	var at string
	if err := s.db.QueryRow(`SELECT created_at FROM sessions WHERE id = ?`, id).Scan(&at); err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, at)
}

// SessionSID is one of the node's sessions' short id, as apps know it, by its row id.
func (s *Store) SessionSID(id int64) (string, error) {
	var hash string
	if err := s.db.QueryRow(`SELECT token_hash FROM sessions WHERE id = ?`, id).Scan(&hash); err != nil {
		return "", err
	}
	return ShortID(hash), nil
}

// SessionAlive says whether one of the node's sessions is still there, by its id.
func (s *Store) SessionAlive(id int64) bool {
	var one int
	return s.db.QueryRow(`SELECT 1 FROM sessions WHERE id = ?`, id).Scan(&one) == nil
}

// SessionApps is one of the node's sessions with the apps it was used for and its person's id, read at the console's
// start so a back-channel logout still reaches the apps a session signed in to before a restart.
type SessionApps struct {
	Hash string
	UID  string
	Apps []string
}

func (s *Store) AllSessionApps() ([]SessionApps, error) {
	rows, err := s.db.Query(`SELECT s.token_hash, p.uid, s.apps FROM sessions s JOIN people p ON p.user_id = s.user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []SessionApps
	for rows.Next() {
		var sa SessionApps
		var apps string
		if err := rows.Scan(&sa.Hash, &sa.UID, &apps); err != nil {
			return nil, err
		}
		sa.Apps = splitList(apps)
		list = append(list, sa)
	}
	return list, rows.Err()
}
