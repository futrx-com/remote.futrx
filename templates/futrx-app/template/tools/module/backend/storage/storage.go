// Package storage is the only place that reads and writes the zz_items table.
package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"time"

	"app/internal/core/problem"
	"app/internal/modules/zzitems/types"
)

// Migrations creates and changes the table.
//
//go:embed migrations
var Migrations embed.FS

const columns = "id, title, details, created_at, updated_at"

// Storage reads and writes zz items.
type Storage struct{ db *sql.DB }

// New uses the app's database.
func New(db *sql.DB) *Storage { return &Storage{db} }

type row interface{ Scan(targets ...any) error }

func read(from row) (types.ZzItem, error) {
	var zzItem types.ZzItem
	var createdAt, updatedAt string
	if err := from.Scan(&zzItem.ID, &zzItem.Title, &zzItem.Details, &createdAt, &updatedAt); err != nil {
		return zzItem, err
	}
	var badCreated, badUpdated error
	zzItem.CreatedAt, badCreated = time.Parse(time.RFC3339Nano, createdAt)
	zzItem.UpdatedAt, badUpdated = time.Parse(time.RFC3339Nano, updatedAt)
	return zzItem, errors.Join(badCreated, badUpdated)
}

// List gives the newest first.
func (s *Storage) List(ctx context.Context, limit int) ([]types.ZzItem, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+columns+" FROM zz_items ORDER BY created_at DESC, id LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []types.ZzItem{}
	for rows.Next() {
		item, err := read(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// Find returns one.
func (s *Storage) Find(ctx context.Context, id string) (types.ZzItem, error) {
	zzItem, err := read(s.db.QueryRowContext(ctx, "SELECT "+columns+" FROM zz_items WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return zzItem, problem.NotFound("This zz item doesn't exist anymore.")
	}
	return zzItem, err
}

// Save adds a zz item, or replaces it if it exists.
func (s *Storage) Save(ctx context.Context, zzItem types.ZzItem) error {
	const precise = "2006-01-02T15:04:05.000000000Z" // Always equally long, so times sort as text.
	_, err := s.db.ExecContext(ctx, `INSERT INTO zz_items (`+columns+`) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET title = excluded.title, details = excluded.details, updated_at = excluded.updated_at`,
		zzItem.ID, zzItem.Title, zzItem.Details, zzItem.CreatedAt.UTC().Format(precise), zzItem.UpdatedAt.UTC().Format(precise))
	return err
}

// Delete removes one. It is fine if it is already gone.
func (s *Storage) Delete(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM zz_items WHERE id = ?", id)
	return err
}
