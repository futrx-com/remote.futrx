// Package upkeep makes a copy of the database every night, and hands one to the user when they ask.
package upkeep

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"app/internal/core/config"
	"app/internal/core/database"
	"app/internal/core/httpapi"
	"app/internal/core/schedule"
)

// Connect registers the nightly copy and the addresses Settings uses.
func Connect(config config.Config, db *sql.DB, clock *schedule.Schedule, routes *httpapi.Routes) error {
	folder := config.Data("backups")
	routes.Private("/api/backup", func(*http.Request) (any, error) {
		newest, err := database.NewestBackup(folder)
		if err != nil || newest.IsZero() {
			return map[string]any{"madeAt": nil}, err
		}
		return map[string]any{"madeAt": newest.UTC()}, nil
	})
	routes.Raw("GET /api/backup/file", func(w http.ResponseWriter, r *http.Request) error { return download(w, r, config, db) })
	return clock.Register(schedule.Job{
		ID: "backup",
		At: []string{"03:30"},
		Run: func(ctx context.Context, _ schedule.Turn) ([]schedule.Message, error) {
			_, err := database.Backup(ctx, db, folder, database.Daily)
			return nil, err
		},
	})
}

func download(w http.ResponseWriter, r *http.Request, config config.Config, db *sql.DB) error {
	folder, err := os.MkdirTemp(config.DataPath, "download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	name, err := database.Backup(r.Context(), db, folder, database.Manual)
	if err != nil {
		return err
	}
	header := w.Header()
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Type", "application/vnd.sqlite3")
	header.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.db"`, config.Slug, time.Now().UTC().Format(time.DateOnly)))
	http.ServeFile(w, r, filepath.Join(folder, name))
	return nil
}
