// Package service holds the rules for zz items.
package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/core/identity"
	"app/internal/core/problem"
	"app/internal/modules/zzitems/types"
)

const (
	maxTitle   = 200
	maxDetails = 10_000
	listed     = 500
)

// Storage is what the rules need from the database.
type Storage interface {
	List(ctx context.Context, limit int) ([]types.ZzItem, error)
	Find(ctx context.Context, id string) (types.ZzItem, error)
	Save(ctx context.Context, zzItem types.ZzItem) error
	Delete(ctx context.Context, id string) error
}

// Service answers the screens.
type Service struct{ storage Storage }

// New makes a service on top of storage.
func New(storage Storage) *Service { return &Service{storage} }

// List gives the newest first.
func (s *Service) List(ctx context.Context) ([]types.ZzItem, error) {
	return s.storage.List(ctx, listed)
}

// Find returns one.
func (s *Service) Find(ctx context.Context, id string) (types.ZzItem, error) {
	return s.storage.Find(ctx, id)
}

// Add saves a new one. If the device sent it before, it stays as it is.
func (s *Service) Add(ctx context.Context, added types.New) (types.ZzItem, error) {
	id, err := identity.From(added.ID)
	if err != nil {
		return types.ZzItem{}, err
	}
	if zzItem, err := s.storage.Find(ctx, id); !problem.IsNotFound(err) {
		return zzItem, err
	}
	now := time.Now().UTC()
	return s.save(ctx, types.ZzItem{ID: id, CreatedAt: now, UpdatedAt: now}, added.Draft)
}

// Change replaces what the user filled in.
func (s *Service) Change(ctx context.Context, id string, draft types.Draft) (types.ZzItem, error) {
	zzItem, err := s.storage.Find(ctx, id)
	if err != nil {
		return zzItem, err
	}
	zzItem.UpdatedAt = time.Now().UTC()
	return s.save(ctx, zzItem, draft)
}

// Delete removes one.
func (s *Service) Delete(ctx context.Context, id string) error { return s.storage.Delete(ctx, id) }

func (s *Service) save(ctx context.Context, zzItem types.ZzItem, draft types.Draft) (types.ZzItem, error) {
	zzItem.Title, zzItem.Details = strings.TrimSpace(draft.Title), strings.TrimSpace(draft.Details)
	if zzItem.Title == "" {
		return zzItem, problem.Invalid("Give it a title.")
	}
	if utf8.RuneCountInString(zzItem.Title) > maxTitle || utf8.RuneCountInString(zzItem.Details) > maxDetails {
		return zzItem, problem.Invalid("That is too long to save.")
	}
	return zzItem, s.storage.Save(ctx, zzItem)
}
