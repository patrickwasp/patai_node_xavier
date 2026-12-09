package store

import (
	"database/sql"
	"errors"
	"strings"
)

const (
	JobQueued    = "queued"
	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
)

// Job is work that takes time, and outlives a restart of the daemon or the unit. BootID is the boot
// that last touched it, which is how a reboot job knows it finished.
// Actor is who asked, as the trail writes it: a person by id (person:<uid>), a token by its name, or schedule.
// ActorName is a person's name from People while they're here.
type Job struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Target    string `json:"target"`
	Actor     string `json:"actor"`
	ActorName string `json:"actor_name,omitempty"`
	State     string `json:"state"`
	Result    string `json:"result"`
	BootID    string `json:"boot_id"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// jobSelect reads jobs, each with its asker's name: a person's display name, or their username without one.
const jobSelect = `SELECT j.id, j.kind, j.target, j.actor, j.state, j.result, j.boot_id, j.created_at, j.updated_at,
	COALESCE(NULLIF(p.display_name, ''), u.name, '')
	FROM jobs j LEFT JOIN people p ON j.actor = 'person:' || p.uid LEFT JOIN users u ON u.id = p.user_id`

func scanJob(row interface{ Scan(...any) error }) (Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.Kind, &j.Target, &j.Actor, &j.State, &j.Result, &j.BootID, &j.CreatedAt, &j.UpdatedAt,
		&j.ActorName)
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNotFound
	}
	if strings.HasPrefix(j.Actor, "person:") && j.ActorName == "" {
		j.ActorName = RemovedPerson
	}
	return j, err
}

// CreateJob queues a job, or returns the one already made with this idempotency key, with created
// false. The audit line goes in the same transaction: work that can't be recorded doesn't happen.
func (s *Store) CreateJob(j Job, key string, a Audit) (Job, bool, error) {
	created := false
	err := s.tx(func(tx *sql.Tx) error {
		var err error
		existing, err := scanJob(tx.QueryRow(jobSelect+` WHERE j.idempotency_key = ?`, key))
		if err == nil {
			j = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		t := now()
		res, err := tx.Exec(`INSERT INTO jobs (kind, target, actor, idempotency_key, state, boot_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, j.Kind, j.Target, j.Actor, key, JobQueued, j.BootID, t, t)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		j, err = scanJob(tx.QueryRow(jobSelect+` WHERE j.id = ?`, id))
		if err != nil {
			return err
		}
		created = true
		return addAudit(tx, a)
	})
	return j, created, err
}

func (s *Store) Job(id int64) (Job, error) {
	return scanJob(s.db.QueryRow(jobSelect+` WHERE j.id = ?`, id))
}

func (s *Store) Jobs(limit int) ([]Job, error) {
	return s.queryJobs(jobSelect+` ORDER BY j.id DESC LIMIT ?`, limit)
}

// OpenJobs are those not finished, oldest first.
func (s *Store) OpenJobs() ([]Job, error) {
	return s.queryJobs(jobSelect + ` WHERE j.state IN ('queued', 'running') ORDER BY j.id`)
}

func (s *Store) queryJobs(query string, args ...any) ([]Job, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, j)
	}
	return list, rows.Err()
}

func (s *Store) SetJob(id int64, state, result, bootID string) error {
	_, err := s.db.Exec(`UPDATE jobs SET state = ?, result = ?, boot_id = ?, updated_at = ? WHERE id = ?`,
		state, result, bootID, now(), id)
	return err
}
