package gotool

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// pinned is the release the scenarios install.
const pinned = "1.25.13"

// oldRelease is an installed release the scenarios upgrade from.
const oldRelease = "0.0.1"

// fakeHost runs go binaries for real and answers dpkg from its fields.
type fakeHost struct {
	host.Exec
	// arch is what dpkg --print-architecture prints.
	arch string
}

// goServer serves official and GitHub archives and the actions manifest.
type goServer struct {
	*httptest.Server
	// release is the version the served archives' go binary reports.
	release string
	// failOfficial makes both official hosts answer 404.
	failOfficial bool
	// failAll makes every archive download answer 404.
	failAll bool
	// archives counts archive downloads.
	archives atomic.Int32
}

// Output answers dpkg and runs everything else.
func (f fakeHost) Output(ctx context.Context, c host.Command) (string, error) {
	if c.Name == "dpkg" {
		if len(c.Args) > 0 && c.Args[0] == "--print-architecture" {
			return f.arch + "\n", nil
		}
		return "", &host.ExitError{Command: c.String(), Code: 1}
	}
	return f.Exec.Output(ctx, c)
}

// newGoServer starts a server whose archives report release.
func newGoServer(t *testing.T, release string) *goServer {
	t.Helper()
	s := &goServer{release: release}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// serve answers one request.
func (s *goServer) serve(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/manifest.json":
		w.Write([]byte(`[{"version":"` + pinned + `","files":[` +
			`{"platform":"darwin","arch":"x64","download_url":"` + s.URL + `/wrong.tgz"},` +
			`{"platform":"linux","arch":"x64","download_url":"` + s.URL + `/github/go-linux-x64.tar.gz"}]}]`))
	case strings.HasSuffix(r.URL.Path, ".tar.gz"):
		s.archives.Add(1)
		official := !strings.HasPrefix(r.URL.Path, "/github/")
		if s.failAll || (official && s.failOfficial) {
			http.NotFound(w, r)
			return
		}
		prefix := "go/"
		if !official {
			prefix = ""
		}
		w.Write(goArchive(s.release, prefix))
	default:
		http.NotFound(w, r)
	}
}

// sources points at the server.
func (s *goServer) sources() Sources {
	return Sources{Official: []string{s.URL + "/google", s.URL + "/godev/"}, Manifest: s.URL + "/manifest.json"}
}

// goArchive is a .tar.gz with a fake go and gofmt under prefix.
func goArchive(release, prefix string) []byte {
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	entries := tar.NewWriter(compressed)
	for name, body := range map[string]string{
		prefix + "bin/go":    "#!/bin/sh\necho 'go version go" + release + " linux/amd64'\n",
		prefix + "bin/gofmt": "#!/bin/sh\nexit 0\n",
	} {
		entries.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		entries.Write([]byte(body))
	}
	entries.Close()
	compressed.Close()
	return buffer.Bytes()
}

// writeGo writes a fake go tree reporting release under dir.
func writeGo(t *testing.T, dir, release string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"go":    "#!/bin/sh\necho 'go version go" + release + " linux/amd64'\n",
		"gofmt": "#!/bin/sh\nexit 0\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, "bin", name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// newToolchain returns a toolchain under a fresh root whose bin directory is
// the only Go on PATH (after extraPath).
func newToolchain(t *testing.T, server *goServer, extraPath ...string) Toolchain {
	t.Helper()
	root := filepath.Join(t.TempDir(), "usr", "local")
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", strings.Join(append([]string{filepath.Join(root, "bin")}, extraPath...), ":"))
	var out bytes.Buffer
	return Toolchain{
		Root:    root,
		Runner:  fakeHost{arch: "amd64"},
		Console: host.Console{Out: &out, Err: &out},
		Sources: server.sources(),
	}
}

// installed returns the release the root's go symlink runs.
func installed(t *testing.T, toolchain Toolchain) string {
	t.Helper()
	return toolchain.Version(context.Background(), filepath.Join(toolchain.Root, "bin", "go"))
}

// linkOld installs an old tree in the root, linked like a real install.
func linkOld(t *testing.T, toolchain Toolchain) {
	t.Helper()
	writeGo(t, filepath.Join(toolchain.Root, "go"), oldRelease)
	if err := toolchain.layout(context.Background()).link(); err != nil {
		t.Fatal(err)
	}
}

func TestArchitectureMappings(t *testing.T) {
	for debian, want := range map[string]string{"amd64": "amd64", "arm64": "arm64", "i386": "386", "armhf": "armv6l", "ppc64el": "ppc64le"} {
		if got, ok := GoArch(debian); !ok || got != want {
			t.Errorf("GoArch(%s) = %s, %v; want %s", debian, got, ok, want)
		}
	}
	if _, ok := GoArch("mipsel"); ok {
		t.Error("mipsel is not a Go Linux architecture")
	}
}

func TestOfficialURLsPreferGoogle(t *testing.T) {
	got := DefaultSources().OfficialURLs(pinned, "arm64")
	want := []string{"https://dl.google.com/go/go1.25.13.linux-arm64.tar.gz", "https://go.dev/dl/go1.25.13.linux-arm64.tar.gz"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("urls = %v, want %v", got, want)
	}
}

func TestFreshInstallThenIdempotentRerun(t *testing.T) {
	server := newGoServer(t, pinned)
	toolchain := newToolchain(t, server)
	if err := toolchain.Ensure(context.Background(), pinned); err != nil {
		t.Fatal(err)
	}
	if got := installed(t, toolchain); got != pinned {
		t.Fatalf("installed %q, want %s", got, pinned)
	}
	if n := server.archives.Load(); n != 1 {
		t.Fatalf("fresh install downloaded %d archives, want 1", n)
	}
	if target, _ := os.Readlink(filepath.Join(toolchain.Root, "bin", "gofmt")); target != filepath.Join(toolchain.Root, "go", "bin", "gofmt") {
		t.Fatalf("gofmt links to %q", target)
	}

	server.failAll = true
	if err := toolchain.Ensure(context.Background(), pinned); err != nil {
		t.Fatalf("rerun with a matching Go: %v", err)
	}
	if n := server.archives.Load(); n != 1 {
		t.Fatalf("a matching Go touched the network (%d downloads)", n)
	}
	leftovers, _ := filepath.Glob(filepath.Join(toolchain.Root, ".go-*"))
	if len(leftovers) != 0 {
		t.Fatalf("staging left behind: %v", leftovers)
	}
}

func TestShadowsAnOlderDistroGo(t *testing.T) {
	server := newGoServer(t, pinned)
	distro := filepath.Join(t.TempDir(), "usr")
	writeGo(t, distro, oldRelease)
	toolchain := newToolchain(t, server, filepath.Join(distro, "bin"))
	if err := toolchain.Ensure(context.Background(), pinned); err != nil {
		t.Fatal(err)
	}
	if got := installed(t, toolchain); got != pinned {
		t.Fatalf("installed %q, want %s", got, pinned)
	}
}

func TestReplacesAnOlderPinnedInstall(t *testing.T) {
	server := newGoServer(t, pinned)
	toolchain := newToolchain(t, server)
	linkOld(t, toolchain)
	if err := toolchain.Ensure(context.Background(), pinned); err != nil {
		t.Fatal(err)
	}
	if got := installed(t, toolchain); got != pinned {
		t.Fatalf("installed %q, want %s", got, pinned)
	}
}

func TestFallsBackToGitHub(t *testing.T) {
	server := newGoServer(t, pinned)
	server.failOfficial = true
	toolchain := newToolchain(t, server)
	if err := toolchain.Ensure(context.Background(), pinned); err != nil {
		t.Fatal(err)
	}
	if got := installed(t, toolchain); got != pinned {
		t.Fatalf("installed %q, want %s", got, pinned)
	}
	if n := server.archives.Load(); n != 3 {
		t.Fatalf("downloaded %d archives, want both official sources and GitHub", n)
	}
}

func TestDownloadFailurePreservesTheOldToolchain(t *testing.T) {
	server := newGoServer(t, pinned)
	server.failAll = true
	toolchain := newToolchain(t, server)
	linkOld(t, toolchain)
	err := toolchain.Ensure(context.Background(), pinned)
	if !errors.Is(err, ErrDownloadFailed) || !strings.Contains(err.Error(), "/github/go-linux-x64.tar.gz") {
		t.Fatalf("err = %v, want a download failure naming every source tried", err)
	}
	if got := installed(t, toolchain); got != oldRelease {
		t.Fatalf("installed %q, want the old %s", got, oldRelease)
	}
}

func TestUnsupportedArchitectureChangesNothing(t *testing.T) {
	server := newGoServer(t, pinned)
	toolchain := newToolchain(t, server)
	linkOld(t, toolchain)
	toolchain.Runner = fakeHost{arch: "mipsel"}
	if err := toolchain.Ensure(context.Background(), pinned); !errors.Is(err, ErrUnsupportedArchitecture) {
		t.Fatalf("err = %v, want ErrUnsupportedArchitecture", err)
	}
	if server.archives.Load() != 0 || installed(t, toolchain) != oldRelease {
		t.Fatal("an unsupported architecture touched the network or the install")
	}
}

func TestRejectsAnArchiveOfTheWrongRelease(t *testing.T) {
	server := newGoServer(t, "9.9.9")
	toolchain := newToolchain(t, server)
	linkOld(t, toolchain)
	err := toolchain.Ensure(context.Background(), pinned)
	if err == nil || !strings.Contains(err.Error(), "Downloaded Go version 9.9.9; expected "+pinned) {
		t.Fatalf("err = %v", err)
	}
	if got := installed(t, toolchain); got != oldRelease {
		t.Fatalf("installed %q, want the old %s", got, oldRelease)
	}
}

// failingRename fails moves of the staged tree into place (install) and of
// the backup back (restore), as the shell test's mv stub did.
func failingRename(root string, install, restore bool) func(string, string) error {
	return func(oldPath, newPath string) error {
		backup := strings.HasPrefix(oldPath, filepath.Join(root, backupPattern)) && filepath.Base(oldPath) == "go"
		staged := filepath.Base(oldPath) == "ready" && newPath == filepath.Join(root, "go")
		if (backup && restore) || (staged && install) {
			return errors.New("injected rename failure")
		}
		return os.Rename(oldPath, newPath)
	}
}

// stagedTree returns a staging directory holding ready/ at release.
func stagedTree(t *testing.T, root, release string) string {
	t.Helper()
	stage := filepath.Join(root, ".test-stage")
	writeGo(t, filepath.Join(stage, "ready"), release)
	return stage
}

// backupDir returns the backup directory left under root.
func backupDir(t *testing.T, root string) string {
	t.Helper()
	backups, _ := filepath.Glob(filepath.Join(root, backupPattern+"*", "go"))
	if len(backups) != 1 {
		t.Fatalf("backups = %v, want exactly one preserved", backups)
	}
	return backups[0]
}

func TestFailedInstallAndRestoreKeepsTheBackup(t *testing.T) {
	toolchain := newToolchain(t, newGoServer(t, pinned))
	writeGo(t, filepath.Join(toolchain.Root, "go"), oldRelease)
	toolchain.rename = failingRename(toolchain.Root, true, true)
	tree := toolchain.layout(context.Background())
	err := tree.install(stagedTree(t, toolchain.Root, pinned), pinned)
	if err == nil {
		t.Fatal("a failed install and restore succeeded")
	}
	backup := backupDir(t, toolchain.Root)
	if got := toolchain.Version(context.Background(), filepath.Join(backup, "bin", "go")); got != oldRelease {
		t.Fatalf("backup runs %q, want %s", got, oldRelease)
	}
	if !strings.Contains(err.Error(), "backup preserved at "+backup) {
		t.Fatalf("err = %v, want the preserved backup path", err)
	}
}

func TestFailedVerificationAndRestoreKeepsTheBackup(t *testing.T) {
	toolchain := newToolchain(t, newGoServer(t, pinned))
	writeGo(t, filepath.Join(toolchain.Root, "go"), oldRelease)
	toolchain.rename = failingRename(toolchain.Root, false, true)
	tree := toolchain.layout(context.Background())
	err := tree.install(stagedTree(t, toolchain.Root, "9.9.9"), pinned)
	if err == nil {
		t.Fatal("a failed verification and restore succeeded")
	}
	backup := backupDir(t, toolchain.Root)
	if !strings.Contains(err.Error(), "backup preserved at "+backup) {
		t.Fatalf("err = %v, want the preserved backup path", err)
	}
}

func TestFailedVerificationRestoresThePreviousTree(t *testing.T) {
	toolchain := newToolchain(t, newGoServer(t, pinned))
	writeGo(t, filepath.Join(toolchain.Root, "go"), oldRelease)
	tree := toolchain.layout(context.Background())
	err := tree.install(stagedTree(t, toolchain.Root, "9.9.9"), pinned)
	if err == nil || !strings.Contains(err.Error(), "restored the previous toolchain") {
		t.Fatalf("err = %v", err)
	}
	if got := toolchain.Version(context.Background(), filepath.Join(toolchain.Root, "go", "bin", "go")); got != oldRelease {
		t.Fatalf("tree runs %q after restore, want %s", got, oldRelease)
	}
}

func TestExtractRefusesEscapingEntries(t *testing.T) {
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	entries := tar.NewWriter(compressed)
	entries.WriteHeader(&tar.Header{Name: "../escape", Mode: 0o644, Typeflag: tar.TypeReg})
	entries.Close()
	compressed.Close()
	path := filepath.Join(t.TempDir(), "evil.tgz")
	if err := os.WriteFile(path, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := (archive{path: path}).extract(dir); !errors.Is(err, errUnsafeEntry) {
		t.Fatalf("err = %v, want errUnsafeEntry", err)
	}
	if !(archive{path: path}).valid() {
		t.Fatal("a readable archive was reported invalid")
	}
	if err := os.WriteFile(path, []byte("not an archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	if (archive{path: path}).valid() {
		t.Fatal("garbage was reported as a valid archive")
	}
}
