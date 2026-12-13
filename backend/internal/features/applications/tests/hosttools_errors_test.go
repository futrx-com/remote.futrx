package tests

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/hosttools"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// A tool the host already provides is accepted, and a name that is a path is
// refused before anything is looked up.
func TestLookupFallsBackToThePathAndRefusesPaths(t *testing.T) {
	path, err := hosttools.Lookup(t.TempDir(), "sh")
	if err != nil || !strings.HasSuffix(path, "/sh") {
		t.Fatalf("lookup sh = %q, %v; want the host's own copy", path, err)
	}
	if _, err := hosttools.Lookup(t.TempDir(), "../sh"); err == nil || !strings.Contains(err.Error(), "invalid tool name") {
		t.Fatalf("lookup ../sh = %v, want an invalid name", err)
	}
}

// Nothing declared means nothing to do, an invalid declaration is refused
// before any download, and an artifact that does not decompress is not
// installed.
func TestEnsureRefusesInvalidToolsAndUndecompressableArtifacts(t *testing.T) {
	in, fetcher, dataDir := toolsInstaller(t, []byte("not gzip at all\n"))
	if err := in.Ensure(context.Background(), nil); err != nil {
		t.Fatalf("ensure nothing = %v", err)
	}
	invalid := tool([]byte("x"), "")
	invalid.Name = "../escape"
	if err := in.Ensure(context.Background(), []service.HostTool{invalid}); err == nil || !strings.Contains(err.Error(), "invalid tool name") {
		t.Fatalf("ensure invalid = %v", err)
	}
	if fetcher.downloads != 0 {
		t.Fatal("downloaded an invalid declaration")
	}
	err := in.Ensure(context.Background(), []service.HostTool{tool([]byte("not gzip at all\n"), "gzip")})
	if err == nil || !strings.Contains(err.Error(), "gzip") {
		t.Fatalf("ensure corrupt gzip = %v", err)
	}
	if _, err := hosttools.Lookup(dataDir, "backup-cli"); err == nil {
		t.Error("an artifact that does not decompress was published")
	}
}

// A download that is refused or cannot be requested is reported, not retried.
func TestDownloadReportsRefusedAndInvalidRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "gone", http.StatusNotFound)
	}))
	defer server.Close()
	downloader := hosttools.NewDownloader(server.Client(), time.Second)
	if _, err := downloader.Fetch(context.Background(), server.URL); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("fetch 404 = %v", err)
	}
	if _, err := downloader.Fetch(context.Background(), "://not a url"); err == nil {
		t.Fatal("fetched an invalid URL")
	}
	if _, err := downloader.Fetch(context.Background(), "http://127.0.0.1:1/unreachable"); err == nil ||
		!strings.Contains(err.Error(), "download http://127.0.0.1:1/unreachable") {
		t.Fatalf("fetch unreachable = %v", err)
	}
}

// failingFetcher cannot download, or serves a body that breaks off.
type failingFetcher struct {
	err  error
	body io.Reader
}

// Fetch fails, or opens the broken body.
func (f failingFetcher) Fetch(context.Context, string) (io.ReadCloser, error) {
	if f.err != nil {
		return nil, f.err
	}
	return io.NopCloser(f.body), nil
}

// brokenBody fails after the first read.
type brokenBody struct{ read bool }

// Read returns a few bytes, then a transfer error.
func (b *brokenBody) Read(data []byte) (int, error) {
	if b.read {
		return 0, errors.New("unexpected EOF")
	}
	b.read = true
	return copy(data, "#!/bin/sh\n"), nil
}

// A download that cannot start, breaks off, or has nowhere to go installs
// nothing and says what went wrong.
func TestEnsureReportsFailedDownloadsAndUnwritableDirectories(t *testing.T) {
	artifact := []byte("#!/bin/sh\n")
	for _, tc := range []struct {
		name    string
		fetcher hosttools.Fetcher
		dataDir func(*testing.T) string
		want    string
	}{
		{"refused download", failingFetcher{err: errors.New("HTTP 503")}, func(t *testing.T) string { return t.TempDir() }, "HTTP 503"},
		{"broken transfer", failingFetcher{body: &brokenBody{}}, func(t *testing.T) string { return t.TempDir() }, "download: unexpected EOF"},
		{"unwritable data directory", failingFetcher{err: errors.New("not reached")}, func(t *testing.T) string {
			file := filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(file, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			return file
		}, "not a directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataDir := tc.dataDir(t)
			err := hosttools.New(dataDir, tc.fetcher).Ensure(context.Background(), []service.HostTool{tool(artifact, "")})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ensure = %v, want %q", err, tc.want)
			}
			if _, err := hosttools.Lookup(dataDir, "backup-cli"); err == nil {
				t.Error("a failed install was published")
			}
		})
	}
}
