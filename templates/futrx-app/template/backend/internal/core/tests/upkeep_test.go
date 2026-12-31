package tests

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"app/internal/core/alive"
	"app/internal/core/config"
	"app/internal/core/database"
	"app/internal/core/process"
	"app/internal/core/testkit"
	"app/internal/core/upkeep"
)

func names(t *testing.T, folder, pattern string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(folder, pattern))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestBackupsAreMadeKeptAndPutBack(t *testing.T) {
	ctx, folder := context.Background(), t.TempDir()
	file, backups := filepath.Join(folder, "app.db"), filepath.Join(folder, "backups")
	db, err := database.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	run := func(sql string) {
		t.Helper()
		if _, err := db.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	run("CREATE TABLE notes (text TEXT)")
	run("INSERT INTO notes VALUES ('kept')")
	good, err := database.Backup(ctx, db, backups, database.Manual)
	if err != nil {
		t.Fatal(err)
	}
	for range 9 {
		if _, err := database.Backup(ctx, db, backups, database.Daily); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if daily, manual := names(t, backups, "daily-*"), names(t, backups, "manual-*"); len(daily) != 7 || len(manual) != 1 {
		t.Fatalf("kept %v and %v", daily, manual)
	}
	run("DELETE FROM notes")
	db.Close()

	damaged := filepath.Join(folder, "damaged.db")
	if err := os.WriteFile(damaged, []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{damaged, filepath.Join(folder, "missing.db")} {
		if database.Restore(ctx, file, backups, bad) == nil {
			t.Fatalf("%s was put back", bad)
		}
	}
	if err := database.Restore(ctx, file, backups, filepath.Join(backups, good)); err != nil {
		t.Fatal(err)
	}
	if db, err = database.Open(file); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var text string
	if err := db.QueryRow("SELECT text FROM notes").Scan(&text); err != nil || text != "kept" {
		t.Fatalf("got %q, %v", text, err)
	}
	if replaced := names(t, backups, "replaced-*.db"); len(replaced) != 1 {
		t.Fatal("the database that was replaced is gone")
	}
}

func TestNightlyBackupAndDownload(t *testing.T) {
	kit := testkit.Start(t)
	app := kit.App
	if err := upkeep.Connect(app.Config, app.DB, app.Schedule, app.Routes); err != nil {
		t.Fatal(err)
	}
	tick(kit, at(t, "2026-05-05 03:30"))
	if made := names(t, app.Config.Data("backups"), "daily-*.db"); len(made) != 1 {
		t.Fatalf("got %v", made)
	}
	response, err := http.Get(kit.URL + "/api/backup/file")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil || !strings.HasPrefix(string(content), "SQLite format 3") || !strings.Contains(response.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("got %d bytes, %v", len(content), err)
	}
	// The client can finish reading before the handler's deferred cleanup runs.
	deadline := time.Now().Add(time.Second)
	for {
		left := names(t, app.Config.DataPath, "download-*")
		if len(left) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("left %v", left)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestTheSystemHearsWhetherTheAppWorks(t *testing.T) {
	kit := testkit.Start(t)
	socket := filepath.Join(t.TempDir(), "socket")
	listener, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: socket, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	heard := func() string {
		listener.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		text := make([]byte, 100)
		count, _ := listener.Read(text)
		return string(text[:count])
	}
	_, port, err := net.SplitHostPort(strings.TrimPrefix(kit.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	number, err := net.LookupPort("tcp", port)
	if err != nil {
		t.Fatal(err)
	}
	alive.New(socket, number, kit.App.DB).Beat(context.Background())
	if got := heard(); !strings.Contains(got, "WATCHDOG=1") {
		t.Fatalf("heard %q", got)
	}
	alive.New(socket, 1, kit.App.DB).Beat(context.Background()) // Nothing answers there.
	if got := heard(); got != "" {
		t.Fatalf("heard %q from an app that doesn't answer", got)
	}
}

func TestOtherProgramsAreLimited(t *testing.T) {
	t.Setenv("APP_SECRET", "hidden")
	ctx := context.Background()
	output, err := process.Run(ctx, process.Options{Program: "env", Limit: time.Second * 5})
	if err != nil || strings.Contains(string(output), "hidden") || !slices.ContainsFunc(strings.Split(string(output), "\n"), func(line string) bool { return strings.HasPrefix(line, "PATH=") }) {
		t.Fatalf("got %s, %v", output, err)
	}
	if _, err := process.Run(ctx, process.Options{Program: "sleep", Args: []string{"5"}, Limit: 50 * time.Millisecond}); err != process.ErrTooLong {
		t.Fatalf("got %v", err)
	}
}

func TestOnlyNamedSecretsAreKept(t *testing.T) {
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "app.json"), []byte(`{"port":3100,"secrets":["WEATHER_KEY","MISSING_KEY"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ROOT", folder)
	t.Setenv("WEATHER_KEY", "sunny")
	t.Setenv("OTHER_APPS_KEY", "hidden")
	config, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if value, found := config.Secret("WEATHER_KEY"); !found || value != "sunny" {
		t.Error("a named secret did not arrive")
	}
	if _, found := config.Secret("MISSING_KEY"); found {
		t.Error("a secret nobody added was found")
	}
	if os.Getenv("OTHER_APPS_KEY") != "" || os.Getenv("WEATHER_KEY") != "" {
		t.Error("secrets stayed where every part of the app can read them")
	}
}
