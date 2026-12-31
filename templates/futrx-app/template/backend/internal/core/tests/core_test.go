package tests

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"app/internal/core/config"
	"app/internal/core/database"
	"app/internal/core/httpapi"
	"app/internal/core/settings"
	"app/internal/core/testkit"
)

func TestMigrationsRunOnceAndKeepABackup(t *testing.T) {
	folder, ctx := t.TempDir(), context.Background()
	backups := filepath.Join(folder, "backups")
	db, err := database.Open(filepath.Join(folder, "db", "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files := fstest.MapFS{"migrations/001_a.sql": {Data: []byte("CREATE TABLE a (x TEXT) STRICT; INSERT INTO a VALUES ('kept');")}}
	for range 2 {
		if err := database.Migrate(ctx, db, backups, "a", files); err != nil {
			t.Fatal(err)
		}
	}
	files["migrations/002_b.sql"] = &fstest.MapFile{Data: []byte("ALTER TABLE a ADD COLUMN y TEXT; SELECT broken FROM nowhere;")}
	if database.Migrate(ctx, db, backups, "a", files) == nil {
		t.Fatal("a broken change was accepted")
	}
	var columns, rows int
	if err := db.QueryRow("SELECT (SELECT count(*) FROM pragma_table_info('a')), (SELECT count(*) FROM a)").Scan(&columns, &rows); err != nil || columns != 1 || rows != 1 {
		t.Fatalf("a broken change was left half done: %d columns, %d rows, %v", columns, rows, err)
	}
	if copies, _ := filepath.Glob(filepath.Join(backups, "*.db")); len(copies) != 1 {
		t.Fatalf("%d backups", len(copies))
	}
	delete(files, "migrations/002_b.sql")
	files["migrations/001_a.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE a (z TEXT) STRICT;")}
	if err := database.Migrate(ctx, db, backups, "a", files); err == nil || !strings.Contains(err.Error(), "changed afterwards") {
		t.Fatalf("an edited old change went unnoticed: %v", err)
	}
}

func TestReadOnlyDatabase(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.db")
	db, err := database.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	reader, err := database.OpenReadOnly(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, change := range []string{"CREATE TABLE x (y)", "PRAGMA query_only = 0; CREATE TABLE x (y)", "DELETE FROM migrations"} {
		if _, err := reader.Exec(change); err == nil {
			t.Errorf("%q was allowed", change)
		}
	}
}

func TestSettings(t *testing.T) {
	kit := testkit.Start(t)
	if err := kit.App.Settings.Define(settings.Setting{Name: "colour", Default: "blue", Check: settings.OneOf("blue", "red")}); err != nil {
		t.Fatal(err)
	}
	var values map[string]any
	kit.Call("GET", "/api/settings", nil, 200, &values)
	if values["colour"] != "blue" {
		t.Fatalf("got %v", values)
	}
	kit.Call("PUT", "/api/settings/colour", map[string]any{"value": "red"}, 200, nil)
	kit.Call("GET", "/api/settings", nil, 200, &values)
	if values["colour"] != "red" {
		t.Fatalf("got %v", values)
	}
	kit.Call("PUT", "/api/settings/colour", map[string]any{"value": "green"}, 400, nil)
	kit.Call("PUT", "/api/settings/colour", map[string]any{"value": nil}, 400, nil)
	kit.Call("PUT", "/api/settings/colour", map[string]any{"value": "red", "extra": 1}, 400, nil)
	kit.Call("PUT", "/api/settings/unknown", map[string]any{"value": 1}, 404, nil)
	kit.Call("PUT", "/api/settings/timeZone", map[string]any{"value": "Mars/Base"}, 400, nil)
}

func TestPendingReleaseOnlyAnswersChecks(t *testing.T) {
	root := t.TempDir()
	pending := filepath.Join(root, "pending")
	if err := os.Symlink("release", pending); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"build.txt", "index.html", "sw.js"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("new"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server := httpapi.NewServer(config.Config{Root: root, DistPath: root, Watcher: "systemd"}, httpapi.NewRoutes())
	check := func(path string, want int) {
		t.Helper()
		result := httptest.NewRecorder()
		server.Handler.ServeHTTP(result, httptest.NewRequest("GET", path, nil))
		if result.Code != want {
			t.Errorf("%s returned %d, want %d", path, result.Code, want)
		}
	}
	check("/healthz", 200)
	check("/build.txt", 200)
	check("/", 503)
	check("/api/app", 503)
	check("/sw.js", 503)
	if err := os.Rename(pending, filepath.Join(root, "live")); err != nil {
		t.Fatal(err)
	}
	check("/", 200)
	check("/api/app", 200)
	check("/sw.js", 200)
}

func TestScreensAndSecurity(t *testing.T) {
	kit := testkit.Start(t)
	dist := kit.App.Config.DistPath
	write := func(name, text string) {
		t.Helper()
		file := filepath.Join(dist, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "<p>screen</p>")
	write("assets/a.js", "plain")
	write("assets/a.js.gz", "")
	zipped, err := os.Create(filepath.Join(dist, "assets/a.js.gz"))
	if err != nil {
		t.Fatal(err)
	}
	writer := gzip.NewWriter(zipped)
	writer.Write([]byte("plain"))
	writer.Close()
	zipped.Close()

	get := func(path string, header ...string) (*http.Response, string) {
		t.Helper()
		request, _ := http.NewRequest("GET", kit.URL+path, nil)
		for n := 0; n < len(header); n += 2 {
			request.Header.Set(header[n], header[n+1])
		}
		response, err := http.DefaultTransport.RoundTrip(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		text, _ := io.ReadAll(response.Body)
		return response, string(text)
	}
	for path, want := range map[string]int{"/": 200, "/any/screen": 200, "/missing.js": 404, "/api/missing": 404, "/../../etc/passwd.txt": 307} {
		if response, _ := get(path); response.StatusCode != want {
			t.Errorf("%s answered %d", path, response.StatusCode)
		}
	}
	response, _ := get("/assets/a.js", "Accept-Encoding", "gzip")
	if response.Header.Get("Content-Encoding") != "gzip" || !strings.Contains(response.Header.Get("Cache-Control"), "immutable") ||
		!strings.HasPrefix(response.Header.Get("Content-Type"), "text/javascript") {
		t.Errorf("wrong headers %v", response.Header)
	}
	if !strings.Contains(response.Header.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Error("no security policy")
	}
	request, _ := http.NewRequest("PUT", kit.URL+"/api/settings/timeZone", strings.NewReader(`{"value":"UTC"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	answer, err := http.DefaultClient.Do(request)
	if err != nil || answer.StatusCode != 403 {
		t.Errorf("another site could change something: %v %v", answer.Status, err)
	}
	answer.Body.Close()
}
