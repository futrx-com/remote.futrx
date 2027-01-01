// Package module says what a module is, and what every module gets to work with.
package module

import (
	"database/sql"
	"io/fs"

	"app/internal/core/agent"
	"app/internal/core/config"
	"app/internal/core/httpapi"
	"app/internal/core/schedule"
	"app/internal/core/settings"
)

// App is handed to every module when the app starts.
type App struct {
	Config   config.Config
	DB       *sql.DB
	Settings *settings.Store
	Schedule *schedule.Schedule
	Routes   *httpapi.Routes
	Agent    *agent.Agent // Remote's workspace socket. Call Choices for availability.
}

// Module is one part of the app. It owns its tables, and nothing else reads or writes them.
type Module struct {
	Name       string
	Migrations fs.FS // Holds migrations/001_name.sql and so on. Leave out without tables.
	Start      func(app App) error
	Stop       func() // Optional: finishes work before the app stops.
}
