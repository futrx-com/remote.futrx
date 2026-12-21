package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/marketplace"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, name, value string) {
	t.Helper()
	check(t, os.MkdirAll(filepath.Dir(name), 0700))
	check(t, os.WriteFile(name, []byte(value), 0600))
}

type fixture struct {
	entries  map[string]applicationsservice.MarketplaceEntry
	archives map[string][]byte
}

func (f fixture) Entries(context.Context) (map[string]applicationsservice.MarketplaceEntry, error) {
	return f.entries, nil
}
func (f fixture) Blocked(context.Context) ([]applications.BlockedRelease, error) {
	return nil, nil
}
func (f fixture) OpenArchive(_ context.Context, r applicationsservice.MarketplaceRelease) (applicationsservice.MarketplaceArchive, error) {
	b := f.archives[r.URL]
	return applicationsservice.MarketplaceArchive{Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b))}, nil
}

type unavailableCatalog struct{ fixture }

func (unavailableCatalog) Entries(context.Context) (map[string]applicationsservice.MarketplaceEntry, error) {
	return nil, context.DeadlineExceeded
}

func TestOfflineConversion(t *testing.T) {
	data := t.TempDir()
	lock, err := os.Create(filepath.Join(data, ".conversations.lock"))
	check(t, err)
	check(t, syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
	if err := migrate(t.Context(), data, nil); err == nil || !strings.Contains(err.Error(), "stop the backend") {
		t.Fatal(err)
	}
	check(t, lock.Close())
	check(t, migrate(t.Context(), data, nil))
	if _, err := os.Stat(filepath.Join(data, "app-packages")); !os.IsNotExist(err) {
		t.Fatal("changed fresh server")
	}
	f := fixture{map[string]applicationsservice.MarketplaceEntry{}, map[string][]byte{}}
	records := filepath.Join(data, "applications", "projects", "one.json")
	const original = `{"one":{"id":"one","applicationId":"a","applicationVersion":"4","name":"instance settings"}}`
	put(t, records, original)
	stale := []string{"build/a/main.go", "build-cache/cache", "bin/a-0123456789abcdef"}
	for _, name := range stale {
		put(t, filepath.Join(data, "applications", name), "stale")
	}
	keep := filepath.Join(data, "applications", "bin", "a-"+strings.Repeat("a", 64))
	put(t, keep, "compiled")
	put(t, filepath.Join(data, "applications", "data", "one", "state"), "keep")
	const manifest = `{"id":"%s","name":"Demo","version":"%s","scopes":["project"]}`
	root := filepath.Join(data, "app-packages", "applications")
	for _, id := range []string{"a", "b"} {
		put(t, filepath.Join(root, id, "application.json"), fmt.Sprintf(manifest, id, "4"))
		put(t, filepath.Join(root, id, "backend", "main.go"), "invalid source must never build")
	}
	if err := migrate(t.Context(), data, unavailableCatalog{}); !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "marketplace catalog") {
		t.Fatalf("unidentified catalog outage: %v", err)
	}
	put(t, filepath.Join(root, "custom", "application.json"), fmt.Sprintf(manifest, "custom", "3"))
	put(t, filepath.Join(root, "custom", "backend", "main.go"), "untrusted")
	put(t, filepath.Join(data, "app-packages", "meta", "custom.json"), "original metadata")
	if runtime.GOOS != "linux" || testing.Short() {
		t.Skip("requires a Linux executable")
	}
	build := t.TempDir()
	put(t, filepath.Join(build, "main.go"), "package main\nfunc main(){}")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", "host", "main.go")
	cmd.Dir = build
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	binary, err := os.ReadFile(filepath.Join(build, "host"))
	check(t, err)
	for _, id := range []string{"a", "b"} {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		for name, content := range map[string][]byte{"application.json": []byte(fmt.Sprintf(manifest, id, "1.0.1")), "bin/host": binary} {
			file, err := w.Create(name)
			check(t, err)
			_, err = file.Write(content)
			check(t, err)
		}
		check(t, w.Close())
		f.archives[id] = buf.Bytes()
		f.entries[id] = applicationsservice.MarketplaceEntry{Versions: []applicationsservice.MarketplaceRelease{
			{Version: "4"}, {Version: "1.0.1", URL: id, SHA256: fmt.Sprintf("%x", sha256.Sum256(buf.Bytes())), Binary: &applications.BinaryRelease{Host: true, Size: int64(buf.Len()), Target: "linux/" + runtime.GOARCH}},
		}}
	}
	f.archives["b"][0] ^= 1
	if err := migrate(t.Context(), data, f); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if _, err := os.Stat(filepath.Join(root, id, "backend", "main.go")); err != nil {
			t.Fatal("partial migration", err)
		}
	}
	f.archives["b"][0] ^= 1
	put(t, records, "{")
	if err := migrate(t.Context(), data, f); err == nil || !strings.Contains(err.Error(), "stage application ownership") {
		t.Fatalf("unreadable instance inventory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "a", "backend", "main.go")); err != nil {
		t.Fatal("activated packages before staging ownership", err)
	}
	put(t, records, original)
	check(t, migrate(t.Context(), data, f))
	check(t, migrate(t.Context(), data, nil))
	for _, name := range stale {
		if _, err := os.Stat(filepath.Join(data, "applications", name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "compiled" {
		t.Fatal(err)
	}
	cat, err := applicationsservice.OpenCatalog(applicationsservice.EmbeddedCatalog(), data)
	check(t, err)
	for _, id := range []string{"a", "b"} {
		if app, ok := cat.Get(id); !ok || app.Version != "1.0.1" {
			t.Fatal(id, cat.Packages())
		}
		if _, err := os.Stat(filepath.Join(root, id, "backend")); !os.IsNotExist(err) {
			t.Fatal("source retained")
		}
	}
	if _, ok := cat.Get("custom"); ok || strings.Join(cat.LegacySources(), ",") != "custom" {
		t.Fatal("unexpected legacy catalog", cat.LegacySources())
	}
	archive := filepath.Join(data, "app-packages", "legacy-source")
	for file, want := range map[string]string{
		filepath.Join(archive, "custom", "backend", "main.go"):      "untrusted",
		filepath.Join(archive, "custom.json"):                       "original metadata",
		records:                                                     original,
		filepath.Join(data, "applications", "data", "one", "state"): "keep",
	} {
		if got, err := os.ReadFile(file); err != nil || string(got) != want {
			t.Fatal(file, err)
		}
	}
}

// TestReleaseArchives exercises the CLI migration against the optional signed
// HTTPS rehearsal feed and actual old packages from tools/check-distribution.
func TestReleaseArchives(t *testing.T) {
	dir := os.Getenv("REMOTE_TEST_DISTRIBUTION")
	if dir == "" {
		t.Skip("requires a distribution rehearsal fixture")
	}
	key, err := os.ReadFile(filepath.Join(dir, "feed.pub"))
	check(t, err)
	server := httptest.NewTLSServer(http.FileServer(http.Dir(filepath.Join(dir, "feed"))))
	defer server.Close()
	client := marketplace.NewDistribution(server.URL, key, server.Client().Transport)
	entries, err := client.Entries(t.Context())
	check(t, err)
	for id, entry := range entries {
		for _, prior := range entry.Predecessors() {
			t.Run(id+"/"+prior, func(t *testing.T) {
				data := t.TempDir()
				z, err := zip.OpenReader(filepath.Join(dir, "legacy", id+"@"+prior+".zip"))
				check(t, err)
				defer z.Close()
				check(t, os.CopyFS(filepath.Join(data, "app-packages", "applications"), &z.Reader))
				check(t, migrate(t.Context(), data, client))
				check(t, migrate(t.Context(), data, nil))
				cat, err := applicationsservice.OpenCatalog(applicationsservice.EmbeddedCatalog(), data)
				check(t, err)
				if app, ok := cat.Get(id); !ok || app.Version != entry.Latest().Version {
					t.Fatal(cat.Packages())
				}
			})
		}
	}
}
