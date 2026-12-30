// Package settings remembers every choice a person makes, so nothing has to be picked twice.
package settings

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sync"
	"time"

	"app/internal/core/httpapi"
	"app/internal/core/problem"
)

// Migrations holds the table.
//
//go:embed migrations
var Migrations embed.FS

const maxSize = 20_000

var validName = regexp.MustCompile(`^[a-z][A-Za-z0-9.]{0,60}$`)

// Setting is one choice. Check is optional and gets the new value as JSON.
type Setting struct {
	Name    string
	Default any
	Check   func(value json.RawMessage) error
}

// Store reads and saves them.
type Store struct {
	db    *sql.DB
	lock  sync.RWMutex
	known map[string]Setting
}

// New makes a store without any settings. Modules add their own with Define.
func New(db *sql.DB) *Store { return &Store{db: db, known: map[string]Setting{}} }

// Define adds a setting. Only defined ones can be saved.
func (s *Store) Define(setting Setting) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	if _, taken := s.known[setting.Name]; taken || !validName.MatchString(setting.Name) {
		return fmt.Errorf("%q is not a new, valid name for a setting", setting.Name)
	}
	s.known[setting.Name] = setting
	return nil
}

// Get fills target with the saved value, or the default.
func (s *Store) Get(ctx context.Context, name string, target any) error {
	setting, err := s.setting(name)
	if err != nil {
		return err
	}
	var text []byte
	err = s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE name = ?", name).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		text, err = json.Marshal(setting.Default)
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(text, target)
}

// Set checks and saves a value.
func (s *Store) Set(ctx context.Context, name string, value any) error {
	setting, err := s.setting(name)
	if err != nil {
		return err
	}
	text, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(text) > maxSize || bytes.Equal(text, []byte("null")) {
		return problem.Invalid("That choice can't be saved.")
	}
	if setting.Check != nil {
		if err := setting.Check(text); err != nil {
			return err
		}
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO settings (name, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		name, string(text), time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) setting(name string) (Setting, error) {
	s.lock.RLock()
	defer s.lock.RUnlock()
	setting, ok := s.known[name]
	if !ok {
		return setting, problem.NotFound("The app doesn't have a setting called " + name + ".")
	}
	return setting, nil
}

func (s *Store) all(ctx context.Context) (map[string]json.RawMessage, error) {
	s.lock.RLock()
	defer s.lock.RUnlock()
	values := make(map[string]json.RawMessage, len(s.known))
	for name, setting := range s.known {
		text, err := json.Marshal(setting.Default)
		if err != nil {
			return nil, err
		}
		values[name] = text
	}
	rows, err := s.db.QueryContext(ctx, "SELECT name, value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, value string
		if err := rows.Scan(&name, &value); err != nil {
			return nil, err
		}
		if _, ok := s.known[name]; ok {
			values[name] = json.RawMessage(value)
		}
	}
	return values, rows.Err()
}

// OneOf is a Check for a choice between texts.
func OneOf(allowed ...string) func(json.RawMessage) error {
	return func(value json.RawMessage) error {
		var text string
		if json.Unmarshal(value, &text) == nil {
			for _, option := range allowed {
				if text == option {
					return nil
				}
			}
		}
		return problem.Invalid("That isn't one of the choices.")
	}
}

// Connect adds the addresses the screens use.
func (s *Store) Connect(routes *httpapi.Routes) {
	routes.Get("/api/settings", func(r *http.Request) (any, error) { return s.all(r.Context()) })
	routes.Put("/api/settings/{name}", func(r *http.Request) (any, error) {
		var body struct {
			Value json.RawMessage `json:"value"`
		}
		if err := httpapi.Read(r, &body); err != nil {
			return nil, err
		}
		if len(body.Value) == 0 {
			return nil, problem.Invalid("That choice can't be saved.")
		}
		return nil, s.Set(r.Context(), r.PathValue("name"), body.Value)
	})
}
