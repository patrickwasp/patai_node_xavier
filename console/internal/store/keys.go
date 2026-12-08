package store

import (
	"database/sql"
	"errors"
	"strings"
)

// Limits are an API key's: the APIs it may use, empty for all of them, and how much at once, in a request and in a
// day. Zero is no limit.
type Limits struct {
	APIs          []string `json:"apis"`
	MaxConcurrent int64    `json:"max_concurrent"`
	MaxBody       int64    `json:"max_body"`
	TokensPerDay  int64    `json:"tokens_per_day"`
	ImagesPerDay  int64    `json:"images_per_day"`
}

// Key is an API key and its limits: a token with the key scope, which reaches the apps' APIs and nothing else.
type Key struct {
	Token
	Limits Limits `json:"limits"`
}

// KeyScope is an API key's scope.
const KeyScope = "key"

// newTokenID is past every token's id there has been, so a new one never takes a deleted one's usage: SQLite would
// reuse the highest.
func newTokenID(tx *sql.Tx) (int64, error) {
	var id int64
	err := tx.QueryRow(`SELECT MAX(id) FROM (SELECT COALESCE(MAX(id), 0) AS id FROM tokens
		UNION ALL SELECT COALESCE(MAX(key_id), 0) FROM ai_requests
		UNION ALL SELECT COALESCE(CAST(value AS INTEGER), 0) FROM meta WHERE key = 'last_token_id')`).Scan(&id)
	if err != nil {
		return 0, err
	}
	id++
	_, err = tx.Exec(`INSERT INTO meta (key, value) VALUES ('last_token_id', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, id)
	return id, err
}

func scanLimits(apis string, l *Limits) {
	l.APIs = []string{}
	for _, api := range strings.Split(apis, ",") {
		if api != "" {
			l.APIs = append(l.APIs, api)
		}
	}
}

// CreateKey makes the token and its limits at once.
func (s *Store) CreateKey(t Token, hash string, l Limits, a Audit) (Key, error) {
	var k Key
	err := s.tx(func(tx *sql.Tx) error {
		t.CreatedAt, t.Scope = now(), KeyScope
		id, err := newTokenID(tx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO tokens (id, name, scope, token_hash, created_by, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, id, t.Name, t.Scope, hash, t.CreatedBy, t.CreatedAt, t.ExpiresAt); err != nil {
			return uniqueErr(err)
		}
		t.ID = id
		if err := setLimits(tx, t.ID, l); err != nil {
			return err
		}
		k = Key{Token: t, Limits: l}
		return addAudit(tx, a)
	})
	return k, err
}

func setLimits(tx *sql.Tx, id int64, l Limits) error {
	_, err := tx.Exec(`INSERT INTO key_limits (token_id, apis, max_concurrent, max_body, tokens_per_day, images_per_day)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (token_id) DO UPDATE SET apis = excluded.apis,
		max_concurrent = excluded.max_concurrent, max_body = excluded.max_body,
		tokens_per_day = excluded.tokens_per_day, images_per_day = excluded.images_per_day`,
		id, strings.Join(l.APIs, ","), l.MaxConcurrent, l.MaxBody, l.TokensPerDay, l.ImagesPerDay)
	return err
}

// SetLimits changes a key's limits.
func (s *Store) SetLimits(id int64, l Limits, a Audit) error {
	return s.tx(func(tx *sql.Tx) error {
		var scope string
		err := tx.QueryRow(`SELECT scope FROM tokens WHERE id = ?`, id).Scan(&scope)
		if errors.Is(err, sql.ErrNoRows) || err == nil && scope != KeyScope {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := setLimits(tx, id, l); err != nil {
			return err
		}
		return addAudit(tx, a)
	})
}

// Keys lists the API keys, with their limits.
func (s *Store) Keys() ([]Key, error) {
	rows, err := s.db.Query(`SELECT t.id, t.name, t.scope, t.created_by, t.created_at, t.expires_at,
		COALESCE(l.apis, ''), COALESCE(l.max_concurrent, 0), COALESCE(l.max_body, 0), COALESCE(l.tokens_per_day, 0),
		COALESCE(l.images_per_day, 0) FROM tokens t LEFT JOIN key_limits l ON l.token_id = t.id
		WHERE t.scope = 'key' ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Key{}
	for rows.Next() {
		var k Key
		var expires sql.NullString
		var apis string
		if err := rows.Scan(&k.ID, &k.Name, &k.Scope, &k.CreatedBy, &k.CreatedAt, &expires, &apis, &k.Limits.MaxConcurrent,
			&k.Limits.MaxBody, &k.Limits.TokensPerDay, &k.Limits.ImagesPerDay); err != nil {
			return nil, err
		}
		if expires.Valid {
			k.ExpiresAt = &expires.String
		}
		scanLimits(apis, &k.Limits)
		list = append(list, k)
	}
	return list, rows.Err()
}

// KeyLimits is a key's limits, or none for one made before them.
func (s *Store) KeyLimits(id int64) (Limits, error) {
	var l Limits
	var apis string
	err := s.db.QueryRow(`SELECT apis, max_concurrent, max_body, tokens_per_day, images_per_day FROM key_limits
		WHERE token_id = ?`, id).Scan(&apis, &l.MaxConcurrent, &l.MaxBody, &l.TokensPerDay, &l.ImagesPerDay)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	scanLimits(apis, &l)
	return l, err
}
