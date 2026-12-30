package schedule

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"time"
)

// Migrations holds the table.
//
//go:embed migrations
var Migrations embed.FS

type storage struct{ db *sql.DB }

// What is remembered about one job.
type state struct {
	turn, problem   string
	ranAt, notified time.Time
	enabled         sql.NullBool
	times           []string
}

func (s state) on() bool { return !s.enabled.Valid || s.enabled.Bool }

func (s state) timesOr(usual []string) []string {
	if len(s.times) > 0 {
		return s.times
	}
	return usual
}

func (s storage) state(ctx context.Context, job string) (state, error) {
	var found state
	var turn, problem, ranAt, notifiedAt, times sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT turn, problem, ran_at, notified_at, enabled, times FROM schedule_jobs WHERE job = ?", job).
		Scan(&turn, &problem, &ranAt, &notifiedAt, &found.enabled, &times)
	if errors.Is(err, sql.ErrNoRows) {
		return found, nil
	}
	if err != nil {
		return found, err
	}
	found.turn, found.problem = turn.String, problem.String
	found.ranAt, _ = time.Parse(time.RFC3339, ranAt.String)
	found.notified, _ = time.Parse(time.RFC3339, notifiedAt.String)
	if times.Valid {
		err = json.Unmarshal([]byte(times.String), &found.times)
	}
	return found, err
}

func (s storage) ran(ctx context.Context, job, turn string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO schedule_jobs (job, turn, ran_at) VALUES (?, ?, ?)
		ON CONFLICT (job) DO UPDATE SET turn = excluded.turn, ran_at = excluded.ran_at`, job, turn, now.UTC().Format(time.RFC3339))
	return err
}

// Remembers what went wrong last, or that all is well again.
func (s storage) ended(ctx context.Context, job string, problem error) error {
	text := sql.NullString{}
	if problem != nil {
		text = sql.NullString{String: problem.Error(), Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO schedule_jobs (job, problem) VALUES (?, ?)
		ON CONFLICT (job) DO UPDATE SET problem = excluded.problem`, job, text)
	return err
}

func (s storage) notified(ctx context.Context, job string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO schedule_jobs (job, notified_at) VALUES (?, ?)
		ON CONFLICT (job) DO UPDATE SET notified_at = excluded.notified_at`, job, now.UTC().Format(time.RFC3339))
	return err
}

func (s storage) choose(ctx context.Context, job string, enabled bool, times []string) error {
	text, err := json.Marshal(times)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO schedule_jobs (job, enabled, times) VALUES (?, ?, ?)
		ON CONFLICT (job) DO UPDATE SET enabled = excluded.enabled, times = excluded.times`, job, enabled, string(text))
	return err
}
