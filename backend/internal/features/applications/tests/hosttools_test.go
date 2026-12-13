package tests

import (
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/hosttools"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// toolsFetcher serves one artifact from memory and counts how often it was
// asked for, so "downloaded again" is distinguishable from "already present".
type toolsFetcher struct {
	artifact  []byte
	downloads int
}

// Fetch serves the artifact.
func (f *toolsFetcher) Fetch(context.Context, string) (io.ReadCloser, error) {
	f.downloads++
	return io.NopCloser(bytes.NewReader(f.artifact)), nil
}

// digest is the hex SHA-256 of b.
func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// gzipped compresses payload.
func gzipped(t *testing.T, payload []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, err := w.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// toolsInstaller installs beneath a temporary data directory, downloading
// artifact. The installed copy is verified by running it, so test artifacts
// are shell scripts.
func toolsInstaller(t *testing.T, artifact []byte) (*hosttools.Installer, *toolsFetcher, string) {
	t.Helper()
	dataDir := t.TempDir()
	fetcher := &toolsFetcher{artifact: artifact}
	return hosttools.New(dataDir, fetcher), fetcher, dataDir
}

// tool declares backup-cli with artifact as this host's download.
func tool(artifact []byte, compression string) service.HostTool {
	return service.HostTool{
		Name:    "backup-cli",
		Version: "1.2.3",
		Downloads: map[string]service.HostToolDownload{
			runtime.GOARCH: {URL: "https://example.invalid/backup-cli", SHA256: digest(artifact), Compression: compression},
		},
	}
}

// The whole point of a declared host tool is that Remote installs exactly what
// the application asked for and can then find it again — without a package manager
// and without touching anything outside its own data directory.
func TestEnsureInstallsDecompressesAndPublishes(t *testing.T) {
	binary := []byte("#!/bin/sh\necho backup\n")
	artifact := gzipped(t, binary)
	in, fetcher, dataDir := toolsInstaller(t, artifact)

	if err := in.Ensure(context.Background(), []service.HostTool{tool(artifact, "gzip")}); err != nil {
		t.Fatal(err)
	}
	path, err := hosttools.Lookup(dataDir, "backup-cli")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, binary) {
		t.Fatalf("installed contents = %q, want the decompressed binary", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("mode = %v, want an executable", info.Mode())
	}
	// The versioned path behind the published name is what makes a later
	// version install beside this one instead of overwriting a binary a running
	// backup is still using.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(hosttools.Dir(dataDir), "backup-cli", "1.2.3", "backup-cli"))
	if err != nil {
		t.Fatal(err)
	}
	if resolved != want {
		t.Errorf("%q resolves to %q, want the version-scoped %q", path, resolved, want)
	}

	// A second Ensure re-verifies but must not re-download.
	if err := in.Ensure(context.Background(), []service.HostTool{tool(artifact, "gzip")}); err != nil {
		t.Fatal(err)
	}
	if fetcher.downloads != 1 {
		t.Errorf("downloads = %d, want the installed copy reused", fetcher.downloads)
	}
}

func TestEnsureSupportsBzip2AndUncompressedArtifacts(t *testing.T) {
	binary := []byte("#!/bin/sh\necho binary contents\n")

	t.Run("uncompressed", func(t *testing.T) {
		in, _, _ := toolsInstaller(t, binary)
		if err := in.Ensure(context.Background(), []service.HostTool{tool(binary, "")}); err != nil {
			t.Fatal(err)
		}
	})

	// compress/bzip2 only decompresses, so the fixture is a known-good archive
	// rather than one produced here.
	t.Run("bzip2", func(t *testing.T) {
		artifact, err := os.ReadFile("testdata/binary.bz2")
		if err != nil {
			t.Skipf("no bzip2 fixture: %v", err)
		}
		in, _, dataDir := toolsInstaller(t, artifact)
		if err := in.Ensure(context.Background(), []service.HostTool{tool(artifact, "bzip2")}); err != nil {
			t.Fatal(err)
		}
		path, err := hosttools.Lookup(dataDir, "backup-cli")
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		want, err := io.ReadAll(bzip2.NewReader(bytes.NewReader(artifact)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("installed contents = %q, want %q", got, want)
		}
	})
}

// A checksum that is not enforced is decoration. Serving different bytes than
// the application declared must leave nothing installed at all.
func TestEnsureRejectsAMismatchedChecksum(t *testing.T) {
	declared := []byte("#!/bin/sh\necho what the application pinned\n")
	in, _, dataDir := toolsInstaller(t, []byte("#!/bin/sh\necho what the network served\n"))

	err := in.Ensure(context.Background(), []service.HostTool{tool(declared, "")})
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v, want a checksum mismatch", err)
	}
	if _, err := hosttools.Lookup(dataDir, "backup-cli"); err == nil {
		t.Error("a tool that failed its checksum must not be installed")
	}
}

// A binary that downloads but will not run is not installed: reporting the
// application as installed would defer the failure to the first backup.
func TestEnsureRejectsABinaryThatWillNotRun(t *testing.T) {
	artifact := []byte("binary\n")
	in, _, dataDir := toolsInstaller(t, artifact)

	if err := in.Ensure(context.Background(), []service.HostTool{tool(artifact, "")}); err == nil {
		t.Fatal("accepted a binary that does not run")
	}
	if _, err := hosttools.Lookup(dataDir, "backup-cli"); err == nil {
		t.Error("an unverified tool must not be published")
	}
}

func TestEnsureRejectsAnUnavailableArchitecture(t *testing.T) {
	artifact := []byte("#!/bin/sh\n")
	in, _, _ := toolsInstaller(t, artifact)
	declared := tool(artifact, "")
	other := "s390x"
	if runtime.GOARCH == other {
		other = "amd64"
	}
	declared.Downloads = map[string]service.HostToolDownload{other: declared.Downloads[runtime.GOARCH]}

	err := in.Ensure(context.Background(), []service.HostTool{declared})
	if err == nil || !strings.Contains(err.Error(), runtime.GOARCH) {
		t.Fatalf("err = %v, want the host architecture named", err)
	}
}

// Validate runs at catalog load, so a malformed declaration fails when the
// application is read rather than on the host of whoever installs it first.
func TestValidateRejectsUnusableDeclarations(t *testing.T) {
	sum := digest([]byte("x"))
	ok := func() service.HostTool {
		return service.HostTool{
			Name:      "backup-cli",
			Version:   "1.2.3",
			Downloads: map[string]service.HostToolDownload{"amd64": {URL: "https://example.invalid/x", SHA256: sum}},
		}
	}
	if err := ok().Validate(); err != nil {
		t.Fatalf("rejected a valid tool: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*service.HostTool)
	}{
		{"no name", func(h *service.HostTool) { h.Name = "" }},
		{"a path for a name", func(h *service.HostTool) { h.Name = "../../bin/sh" }},
		{"a hidden name", func(h *service.HostTool) { h.Name = ".ssh" }},
		{"no version", func(h *service.HostTool) { h.Version = "" }},
		{"a path for a version", func(h *service.HostTool) { h.Version = "../etc" }},
		{"no downloads", func(h *service.HostTool) { h.Downloads = nil }},
		{"a plaintext download", func(h *service.HostTool) {
			h.Downloads["amd64"] = service.HostToolDownload{URL: "http://example.invalid/x", SHA256: sum}
		}},
		{"a download carrying credentials", func(h *service.HostTool) {
			h.Downloads["amd64"] = service.HostToolDownload{URL: "https://user:pass@example.invalid/x", SHA256: sum}
		}},
		{"no checksum", func(h *service.HostTool) {
			h.Downloads["amd64"] = service.HostToolDownload{URL: "https://example.invalid/x"}
		}},
		{"a truncated checksum", func(h *service.HostTool) {
			h.Downloads["amd64"] = service.HostToolDownload{URL: "https://example.invalid/x", SHA256: sum[:32]}
		}},
		{"unsupported compression", func(h *service.HostTool) {
			h.Downloads["amd64"] = service.HostToolDownload{URL: "https://example.invalid/x", SHA256: sum, Compression: "xz"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := ok()
			tc.mutate(&h)
			if err := h.Validate(); err == nil {
				t.Error("want a validation error, got nil")
			}
		})
	}
}

// A host that never installs such an application has nothing to look up, and must be
// told so rather than silently falling back to something unpinned.
func TestLookupReportsAToolThatWasNeverInstalled(t *testing.T) {
	if _, err := hosttools.Lookup(t.TempDir(), "definitely-not-a-real-binary"); err == nil {
		t.Fatal("want an error for a tool nobody installed")
	}
}

func TestDownloadStallStopsHeadersOrBodyWithoutRetry(t *testing.T) {
	for _, stage := range []string{"headers", "body"} {
		t.Run(stage, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if stage == "body" {
					w.WriteHeader(http.StatusOK)
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			}))
			defer server.Close()
			started := time.Now()
			body, err := hosttools.NewDownloader(server.Client(), 30*time.Millisecond).Fetch(context.Background(), server.URL)
			if err == nil {
				_, err = io.ReadAll(body)
				body.Close()
			}
			if err == nil || !strings.Contains(err.Error(), "connection stalled") {
				t.Fatalf("stall error=%v", err)
			}
			if requests.Load() != 1 || time.Since(started) > time.Second {
				t.Fatal("stalled request retried or exceeded its deadline")
			}
		})
	}
}

func TestDownloadMayOutliveIdleDeadlineWhileMakingProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i < 12; i++ {
			_, _ = io.WriteString(w, "chunk\n")
			w.(http.Flusher).Flush()
			time.Sleep(15 * time.Millisecond)
		}
	}))
	defer server.Close()
	body, err := hosttools.NewDownloader(server.Client(), 100*time.Millisecond).Fetch(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil || strings.Count(string(data), "chunk") != 12 {
		t.Fatalf("progressing download=%q %v", data, err)
	}
}
