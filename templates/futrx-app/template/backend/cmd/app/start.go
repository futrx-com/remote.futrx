package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"

	"app/internal/core/agent"
	"app/internal/core/alive"
	"app/internal/core/config"
	"app/internal/core/database"
	"app/internal/core/httpapi"
	"app/internal/core/module"
	"app/internal/core/schedule"
	"app/internal/core/settings"
	"app/internal/core/upkeep"
)

type running struct {
	server   *http.Server
	routes   *httpapi.Routes
	schedule *schedule.Schedule
	db       *sql.DB
	stops    []func()
	cancel   context.CancelFunc
}

// Puts everything together: database, settings, schedule, modules, web server.
func start(ctx context.Context, config config.Config) (*running, error) {
	db, err := database.Open(config.Data("db", "app.db"))
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	migrate := func(owner string, files fs.FS) error {
		return database.Migrate(ctx, db, config.Data("backups"), owner, files)
	}
	if err := errors.Join(migrate("settings", settings.Migrations), migrate("schedule", schedule.Migrations)); err != nil {
		return nil, err
	}
	store := settings.New(db)
	if err := defineShared(store); err != nil {
		return nil, err
	}
	schedule, err := schedule.New(db, store, config.TimeZone)
	if err != nil {
		return nil, err
	}
	app := module.App{Config: config, DB: db, Settings: store, Schedule: schedule, Routes: httpapi.NewRoutes(), Agent: agent.From(config)}
	store.Connect(app.Routes)
	schedule.Connect(app.Routes)
	if err := upkeep.Connect(config, db, schedule, app.Routes); err != nil {
		return nil, err
	}

	running := &running{schedule: schedule, db: db, routes: app.Routes}
	for _, part := range modules() {
		if part.Migrations != nil {
			if err := migrate(part.Name, part.Migrations); err != nil {
				return nil, err
			}
		}
		if err := part.Start(app); err != nil {
			return nil, fmt.Errorf("%s: %w", part.Name, err)
		}
		if part.Stop != nil {
			running.stops = append(running.stops, part.Stop)
		}
	}
	running.server = httpapi.NewServer(config, app.Routes)
	return running, nil
}

// Choices that belong to no single module.
func defineShared(store *settings.Store) error {
	return errors.Join(
		store.Define(settings.Setting{Name: "theme", Default: "system", Check: settings.OneOf("system", "light", "dark")}),
		store.Define(settings.Setting{Name: "installHidden", Default: false, Check: func(value json.RawMessage) error {
			var hidden bool
			return json.Unmarshal(value, &hidden)
		}}),
	)
}

// Starts the clock. The web server has to answer already, because the first beat checks that.
func (r *running) startClock(ctx context.Context, config config.Config) {
	ctx, r.cancel = context.WithCancel(ctx)
	r.schedule.Start(ctx, alive.New(config.Watcher, config.Port, r.db).Beat)
}

func (r *running) stop(ctx context.Context) error {
	r.routes.CloseLive()
	err := r.server.Shutdown(ctx)
	r.cancel()
	for _, stop := range r.stops {
		stop()
	}
	r.schedule.Wait()
	return errors.Join(err, r.db.Close())
}
