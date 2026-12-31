// Package testkit starts one module with an empty database, so tests go through the same addresses as the screens.
package testkit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/internal/core/config"
	"app/internal/core/database"
	"app/internal/core/httpapi"
	"app/internal/core/module"
	"app/internal/core/schedule"
	"app/internal/core/settings"
)

// Kit is a running app with only the modules under test.
type Kit struct {
	App   module.App
	URL   string
	Agent *Agent // What the agent was asked and says.
	t     *testing.T
}

// Start runs the modules until the test ends.
func Start(t *testing.T, parts ...module.Module) *Kit {
	t.Helper()
	folder := t.TempDir()
	config := config.Config{Name: "Test", TimeZone: "UTC", DataPath: folder, DistPath: folder}
	db, err := database.Open(config.Data("db", "app.db"))
	must(t, err)
	ctx := context.Background()
	must(t, errors.Join(
		database.Migrate(ctx, db, config.Data("backups"), "settings", settings.Migrations),
		database.Migrate(ctx, db, config.Data("backups"), "schedule", schedule.Migrations),
	))
	store := settings.New(db)
	schedule, err := schedule.New(db, store, config.TimeZone)
	must(t, err)
	stand, agent := startAgent(t)
	app := module.App{Config: config, DB: db, Settings: store, Schedule: schedule, Routes: httpapi.NewRoutes(), Agent: agent}
	store.Connect(app.Routes)
	schedule.Connect(app.Routes)
	for _, part := range parts {
		if part.Migrations != nil {
			must(t, database.Migrate(ctx, db, config.Data("backups"), part.Name, part.Migrations))
		}
		must(t, part.Start(app))
	}
	server := httptest.NewServer(httpapi.NewServer(config, app.Routes).Handler)
	t.Cleanup(func() {
		app.Routes.CloseLive()
		server.Close()
		for _, part := range parts {
			if part.Stop != nil {
				part.Stop()
			}
		}
		schedule.Wait()
		db.Close()
	})
	return &Kit{App: app, URL: server.URL, Agent: stand, t: t}
}

// Call sends body as JSON, checks the status, and fills answer if it is not nil.
func (k *Kit) Call(method, path string, body any, status int, answer any) {
	k.t.Helper()
	var content io.Reader
	if body != nil {
		text, err := json.Marshal(body)
		must(k.t, err)
		content = bytes.NewReader(text)
	}
	request, err := http.NewRequest(method, k.URL+path, content)
	must(k.t, err)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	must(k.t, err)
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	must(k.t, err)
	if response.StatusCode != status {
		k.t.Fatalf("%s %s answered %d instead of %d: %s", method, path, response.StatusCode, status, text)
	}
	if answer != nil {
		must(k.t, json.Unmarshal(text, answer))
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
