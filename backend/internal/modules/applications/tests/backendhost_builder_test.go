package tests

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/backendhost"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// The builder's decisions — which package it compiles, the module files it
// generates, the environment the toolchain runs in, how it names and prunes
// binaries — are observed here through a stand-in toolchain: a shell script
// that records how it was invoked and then does what the test asks of it.

// hostFakeGoPrelude records one invocation. It uses shell builtins only, so it
// runs under an environment that carries no PATH.
const hostFakeGoPrelude = `#!/bin/sh
out=
prev=
for arg in "$@"; do
	if [ "$prev" = -o ]; then out=$arg; fi
	prev=$arg
done
{
	printf 'dir=%s\n' "$(pwd)"
	printf 'entry=%s\n' "$arg"
	printf 'out=%s\n' "$out"
	printf 'args=%s\n' "$*"
	printf 'GOWORK=%s\n' "$GOWORK"
	printf 'GOPROXY=%s\n' "$GOPROXY"
	printf 'GOFLAGS=%s\n' "$GOFLAGS"
	printf 'GOCACHE=%s\n' "$GOCACHE"
	printf 'HOME=%s\n' "$HOME"
	printf 'PATH=%s\n' "$PATH"
	printf '%s\n' ---
} >> "$HOST_FAKE_GO_LOG"
`

const (
	// hostFakeSucceed produces an (empty) binary.
	hostFakeSucceed = `: > "$out"` + "\n"
	// hostFakeFail fails both attempts the way a compiler error does.
	hostFakeFail = `printf 'main.go:2:15: undefined: nothing\n' >&2` + "\nexit 1\n"
	// hostFakeOfflineMiss fails only without the network.
	hostFakeOfflineMiss = `if [ "$GOPROXY" = off ]; then printf 'module lookup disabled by GOPROXY=off\n' >&2; exit 1; fi` +
		"\n" + `: > "$out"` + "\n"
	// hostFakeNoOutput claims success without producing a binary.
	hostFakeNoOutput = "exit 0\n"
	// hostFakeNotABackend produces a program that exits instead of serving.
	hostFakeNotABackend = `printf '#!/bin/sh\nexit 3\n' > "$out"` + "\n"
	// hostFakeHang never finishes; @SLEEP@ is replaced with sleep's path.
	hostFakeHang = "exec @SLEEP@ 60\n"
	// hostFakeOfflineMissThenHang fails offline and then hangs on the network.
	hostFakeOfflineMissThenHang = `if [ "$GOPROXY" = off ]; then exit 1; fi` + "\nexec @SLEEP@ 60\n"
)

// hostFakeGo writes a stand-in toolchain running body after the prelude and
// returns its path and the log of its invocations.
func hostFakeGo(t *testing.T, body string) (string, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in toolchain is a POSIX shell script")
	}
	if strings.Contains(body, "@SLEEP@") {
		sleep, err := exec.LookPath("sleep")
		if err != nil {
			t.Skipf("no sleep command: %v", err)
		}
		body = strings.ReplaceAll(body, "@SLEEP@", sleep)
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := strings.Replace(hostFakeGoPrelude, `"$HOST_FAKE_GO_LOG"`, "'"+log+"'", 1) + body
	tool := filepath.Join(dir, "go")
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatalf("write stand-in toolchain: %v", err)
	}
	return tool, log
}

// hostFakeCalls reads the recorded invocations, oldest first.
func hostFakeCalls(t *testing.T, log string) []map[string]string {
	t.Helper()
	data, err := os.ReadFile(log)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read toolchain log: %v", err)
	}
	var calls []map[string]string
	current := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if line == "---" {
			calls = append(calls, current)
			current = map[string]string{}
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		current[key] = value
	}
	return calls
}

// hostFingerprint is the fingerprint half of a binary named
// "<applicationID>-<fingerprint>".
func hostFingerprint(t *testing.T, binary, applicationID string) string {
	t.Helper()
	name := filepath.Base(binary)
	fingerprint, ok := strings.CutPrefix(name, applicationID+"-")
	if !ok || fingerprint == "" || strings.Contains(fingerprint, "-") {
		t.Fatalf("binary %s is not named <%s>-<fingerprint>", name, applicationID)
	}
	return fingerprint
}

// hostFakeBuild builds source for applicationID with a stand-in toolchain in a
// fresh root and returns the binary.
func hostFakeBuild(t *testing.T, applicationID string, source fs.FS) string {
	t.Helper()
	tool, _ := hostFakeGo(t, hostFakeSucceed)
	binary, err := backendhost.NewBuilder(t.TempDir(), tool, os.Environ).Build(context.Background(), applicationID, source)
	if err != nil {
		t.Fatalf("build %s: %v", applicationID, err)
	}
	return binary
}

// hostFailedBuildDir runs a build that fails and returns the generated build
// directory it leaves behind for inspection.
func hostFailedBuildDir(t *testing.T, applicationID string, source fs.FS) string {
	t.Helper()
	tool, _ := hostFakeGo(t, hostFakeFail)
	root := t.TempDir()
	if _, err := backendhost.NewBuilder(root, tool, os.Environ).Build(context.Background(), applicationID, source); err == nil {
		t.Fatal("the failing toolchain produced a binary")
	}
	matches, err := filepath.Glob(filepath.Join(root, "build", applicationID+"-*"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("build directories = %v, %v; want exactly one", matches, err)
	}
	return matches[0]
}

func TestBackendEntryPrefersTheRootAndKeepsLegacyAPIFallback(t *testing.T) {
	tests := []struct {
		name  string
		files fstest.MapFS
		want  string
	}{
		{
			name: "canonical root",
			files: fstest.MapFS{
				"main.go":    {Data: []byte("package main")},
				"api/api.go": {Data: []byte("package api")},
			},
			want: ".",
		},
		{
			name: "legacy api executable",
			files: fstest.MapFS{
				"api/main.go": {Data: []byte("package main")},
			},
			want: "./api",
		},
		{
			// A test file is not a composition root.
			name: "legacy api executable beside root tests",
			files: fstest.MapFS{
				"main_test.go": {Data: []byte("package main")},
				"api/main.go":  {Data: []byte("package main")},
			},
			want: "./api",
		},
		{
			name: "no Go source at either entry",
			files: fstest.MapFS{
				"README.md": {Data: []byte("nothing to build")},
			},
			want: ".",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tool, log := hostFakeGo(t, hostFakeSucceed)
			builder := backendhost.NewBuilder(t.TempDir(), tool, os.Environ)
			if _, err := builder.Build(context.Background(), "entry", test.files); err != nil {
				t.Fatalf("build: %v", err)
			}
			calls := hostFakeCalls(t, log)
			if len(calls) != 1 {
				t.Fatalf("toolchain ran %d times, want 1", len(calls))
			}
			if got := calls[0]["entry"]; got != test.want {
				t.Fatalf("compiled package = %q, want %q", got, test.want)
			}
		})
	}
}

// The fallback is used when build info is unavailable, which is exactly the
// case under `go test` — so a stale constant would be invisible until a backend
// failed to build on a server. Pin it to the server's own requirement.
func TestGoPluginFallbackMatchesGoMod(t *testing.T) {
	raw, err := os.ReadFile("../../../../go.mod")
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	pattern := regexp.MustCompile(
		`(?m)^\s*` + regexp.QuoteMeta(applications.GoPluginModule) + `\s+(v\S+)`)
	match := pattern.FindSubmatch(raw)
	if match == nil {
		t.Fatalf("%s is not required by the server's go.mod", applications.GoPluginModule)
	}
	if got := string(match[1]); got != applications.GoPluginFallbackVersion {
		t.Errorf("GoPluginFallbackVersion = %s, go.mod requires %s", applications.GoPluginFallbackVersion, got)
	}
}

// The generated module files are part of a backend's build fingerprint, so an
// unstable rendering would invalidate every cached binary on every start.
func TestGeneratedModuleFilesAreStable(t *testing.T) {
	source := hostSourceFS("package main\nfunc main() {}\n")
	first := hostFailedBuildDir(t, "example", source)
	second := hostFailedBuildDir(t, "example", source)
	if filepath.Base(first) != filepath.Base(second) {
		t.Errorf("one source built under two fingerprints: %s, %s", filepath.Base(first), filepath.Base(second))
	}

	read := func(dir, name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read generated %s: %v", name, err)
		}
		return string(data)
	}
	for name, file := range map[string]string{"backend": "src/go.mod", "sdk": "sdk/go.mod"} {
		once, again := read(first, file), read(second, file)
		if once != again {
			t.Errorf("%s go.mod is not stable:\n%s\n---\n%s", name, once, again)
		}
		if !strings.Contains(once, applications.GoPluginModule) {
			t.Errorf("%s go.mod does not pin %s:\n%s", name, applications.GoPluginModule, once)
		}
	}
	backend := read(first, "src/go.mod")
	// The replace is what keeps the SDK's canonical import path working, so
	// the same backend source compiles in a checkout and in a build directory.
	if !strings.Contains(backend, "replace "+api.ModulePath+" => ../sdk") {
		t.Errorf("backend go.mod does not replace the SDK:\n%s", backend)
	}
	if strings.Count(backend, api.ModulePath+" v") > 1 {
		t.Errorf("the SDK is required more than once:\n%s", backend)
	}
	if !strings.Contains(backend, "module futrx.local/catalog/applications/example/backend") {
		t.Errorf("backend go.mod does not match the catalog package path:\n%s", backend)
	}
	if sdk := read(first, "sdk/go.mod"); !strings.Contains(sdk, "module "+api.ModulePath+"\n") {
		t.Errorf("sdk go.mod does not declare the SDK module:\n%s", sdk)
	}
	if _, err := os.Stat(filepath.Join(first, "sdk", filepath.FromSlash(api.PackageDir))); err != nil {
		t.Errorf("the SDK source was not materialized beside the backend: %v", err)
	}
}

func TestBackendBuildDisablesExternalGoWorkspaces(t *testing.T) {
	tool, log := hostFakeGo(t, hostFakeSucceed)
	workspace := func() []string {
		return append(os.Environ(), "GOWORK="+filepath.Join(t.TempDir(), "go.work"))
	}
	if _, err := backendhost.NewBuilder(t.TempDir(), tool, workspace).Build(
		context.Background(), "workspace", hostSourceFS("package main")); err != nil {
		t.Fatalf("build: %v", err)
	}
	calls := hostFakeCalls(t, log)
	if len(calls) != 1 {
		t.Fatalf("toolchain ran %d times, want 1", len(calls))
	}
	if got := calls[0]["GOWORK"]; got != "off" {
		t.Fatalf("GOWORK = %q, want off", got)
	}
}

// Fingerprints must change when any input does, and only then: a collision is
// a stale binary someone has to diagnose, and needless churn is a rebuild on
// every start. The SDK source, its go.mod, and the Go version are fixed by the
// server build and cannot be varied from a test; every input an application
// controls is varied here.
func TestFingerprintCoversEveryInput(t *testing.T) {
	base := fstest.MapFS{"main.go": {Data: []byte("package main")}}
	reference := hostFingerprint(t, hostFakeBuild(t, "app", base), "app")

	if again := hostFingerprint(t, hostFakeBuild(t, "app", base), "app"); again != reference {
		t.Error("identical inputs produced different fingerprints")
	}
	for name, changed := range map[string]string{
		"backend source": hostFingerprint(t, hostFakeBuild(t, "app",
			fstest.MapFS{"main.go": {Data: []byte("package main // edited")}}), "app"),
		"backend file name": hostFingerprint(t, hostFakeBuild(t, "app",
			fstest.MapFS{"other.go": {Data: []byte("package main")}}), "app"),
		"added backend file": hostFingerprint(t, hostFakeBuild(t, "app",
			fstest.MapFS{"main.go": {Data: []byte("package main")}, "api/api.go": {Data: []byte("package api")}}), "app"),
		// The application id reaches the fingerprint only through the module
		// path of the generated backend go.mod.
		"backend go.mod": hostFingerprint(t, hostFakeBuild(t, "app2", base), "app2"),
	} {
		if changed == reference {
			t.Errorf("changing the %s did not change the fingerprint", name)
		}
	}

	// Length prefixing is what stops "ab" + "c" hashing as "a" + "bc".
	split := hostFingerprint(t, hostFakeBuild(t, "app", fstest.MapFS{"ma": {Data: []byte("in.go")}}), "app")
	joined := hostFingerprint(t, hostFakeBuild(t, "app", fstest.MapFS{"m": {Data: []byte("ain.go")}}), "app")
	if split == joined {
		t.Error("fingerprint inputs are not length-prefixed")
	}
}

// Pruning an application's old binaries must not reach into another application's. Application
// ids may contain a dash, so "s3" and "s3-disk" both produce names starting
// "s3-" — and deleting a live binary out from under a running application would take
// it down until something rebuilt it.
func TestPruneStaleLeavesAnotherApplicationAlone(t *testing.T) {
	tool, _ := hostFakeGo(t, hostFakeSucceed)
	root := t.TempDir()
	binaries := filepath.Join(root, "bin")
	if err := os.MkdirAll(binaries, 0o755); err != nil {
		t.Fatal(err)
	}
	planted := []string{
		"s3-aaaaaaaaaaaaaaaa",          // this application, stale
		"s3-bbbbbbbbbbbbbbbb.tmp",      // this application, a failed compile
		"s3-disk-cccccccccccccccc",     // a different application entirely
		"s3-disk-dddddddddddddddd.tmp", // and its failed compile
		"s3-notes",
		"notes", // nobody's binary
	}
	for _, name := range planted {
		if err := os.WriteFile(filepath.Join(binaries, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	current, err := backendhost.NewBuilder(root, tool, os.Environ).Build(context.Background(), "s3", hostSourceFS("package main"))
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	for name, want := range map[string]bool{
		filepath.Base(current):         true,
		"s3-aaaaaaaaaaaaaaaa":          false,
		"s3-bbbbbbbbbbbbbbbb.tmp":      false,
		"s3-disk-cccccccccccccccc":     true,
		"s3-disk-dddddddddddddddd.tmp": true,
		"s3-notes":                     true,
		"notes":                        true,
	} {
		_, err := os.Stat(filepath.Join(binaries, name))
		if got := err == nil; got != want {
			t.Errorf("%s exists = %v, want %v", name, got, want)
		}
	}
}

// Concurrent builds of one application share a single compile.
func TestConcurrentBuildsOfOneApplicationCompileOnce(t *testing.T) {
	tool, log := hostFakeGo(t, hostFakeSucceed)
	builder := backendhost.NewBuilder(t.TempDir(), tool, os.Environ)
	const builds = 8
	binaries := make(chan string, builds)
	var group sync.WaitGroup
	for range builds {
		group.Add(1)
		go func() {
			defer group.Done()
			binary, err := builder.Build(context.Background(), "shared", hostSourceFS("package main"))
			if err != nil {
				t.Errorf("build: %v", err)
			}
			binaries <- binary
		}()
	}
	group.Wait()
	close(binaries)
	seen := map[string]bool{}
	for binary := range binaries {
		seen[binary] = true
	}
	if len(seen) != 1 {
		t.Errorf("concurrent builds produced %d binaries: %v", len(seen), seen)
	}
	if calls := hostFakeCalls(t, log); len(calls) != 1 {
		t.Errorf("toolchain ran %d times, want 1", len(calls))
	}
}

// The first attempt is offline, because the server's own build already holds
// every pinned module; only a backend that needs more reaches the network.
func TestBuildFallsBackToTheNetworkWhenTheOfflineBuildFails(t *testing.T) {
	tool, log := hostFakeGo(t, hostFakeOfflineMiss)
	root := t.TempDir()
	builder := backendhost.NewBuilder(root, tool, func() []string {
		return append(os.Environ(), "GOPROXY=https://proxy.example")
	})
	binary, err := builder.Build(context.Background(), "online", hostSourceFS("package main"))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	info, err := os.Stat(binary)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("installed binary = %v, %v; want mode 0755", info, err)
	}
	if _, err := os.Stat(binary + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("the temporary binary was left behind: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(root, "build", "*")); len(matches) != 0 {
		t.Errorf("a successful build kept its build directory: %v", matches)
	}

	calls := hostFakeCalls(t, log)
	if len(calls) != 2 {
		t.Fatalf("toolchain ran %d times, want an offline and an online attempt", len(calls))
	}
	if calls[0]["GOPROXY"] != "off" || calls[1]["GOPROXY"] != "https://proxy.example" {
		t.Errorf("GOPROXY = %q then %q, want off then the inherited proxy", calls[0]["GOPROXY"], calls[1]["GOPROXY"])
	}
	for index, call := range calls {
		if call["GOFLAGS"] != "-mod=mod" || call["GOCACHE"] != filepath.Join(root, "build-cache") {
			t.Errorf("attempt %d: GOFLAGS=%q GOCACHE=%q", index, call["GOFLAGS"], call["GOCACHE"])
		}
		if !strings.HasSuffix(call["dir"], filepath.Join("build", "online-"+hostFingerprint(t, binary, "online"), "src")) {
			t.Errorf("attempt %d ran in %s, want the generated module", index, call["dir"])
		}
		if call["out"] != binary+".tmp" {
			t.Errorf("attempt %d wrote %s, want %s.tmp", index, call["out"], binary)
		}
		for _, flag := range []string{"build", "-trimpath", "-buildvcs=false"} {
			if !strings.Contains(" "+call["args"]+" ", " "+flag+" ") {
				t.Errorf("attempt %d args %q lack %s", index, call["args"], flag)
			}
		}
	}
}

// The toolchain inherits only what Environ returns. A server running as a
// system user may have no HOME, and a toolchain that cannot cache fails.
func TestBuildEnvironmentInheritsOnlyWhatEnvironReturns(t *testing.T) {
	tool, log := hostFakeGo(t, hostFakeSucceed)
	root := t.TempDir()
	if _, err := backendhost.NewBuilder(root, tool, nil).Build(context.Background(), "bare", hostSourceFS("package main")); err != nil {
		t.Fatalf("build with no environment: %v", err)
	}
	tool, inherited := hostFakeGo(t, hostFakeSucceed)
	environ := func() []string { return []string{"HOME=/srv/remote", "PATH=/opt/toolchain/bin"} }
	if _, err := backendhost.NewBuilder(t.TempDir(), tool, environ).Build(context.Background(), "bare", hostSourceFS("package main")); err != nil {
		t.Fatalf("build with an environment: %v", err)
	}

	// The fake toolchain is a shell script, and the shell supplies its own
	// PATH when it inherits none, so only HOME tells what was inherited.
	bare := hostFakeCalls(t, log)
	if len(bare) != 1 || bare[0]["HOME"] != filepath.Join(root, "home") || bare[0]["GOWORK"] != "off" {
		t.Errorf("toolchain with no environment ran with %v", bare)
	}
	given := hostFakeCalls(t, inherited)
	if len(given) != 1 || given[0]["HOME"] != "/srv/remote" || given[0]["PATH"] != "/opt/toolchain/bin" {
		t.Errorf("toolchain did not inherit its environment: %v", given)
	}
}

func TestBuildReportsBothAttemptsWhenTheNetworkBuildFails(t *testing.T) {
	tool, log := hostFakeGo(t, hostFakeFail)
	root := t.TempDir()
	source := hostSourceFS("package main\nfunc main() { nothing() }\n")
	_, err := backendhost.NewBuilder(root, tool, os.Environ).Build(context.Background(), "broken", source)
	if err == nil {
		t.Fatal("a failed compile produced a binary")
	}
	for _, want := range []string{`compile backend "broken"`, "undefined: nothing", "(offline attempt: main.go:2:15: undefined: nothing)"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	if calls := hostFakeCalls(t, log); len(calls) != 2 {
		t.Errorf("toolchain ran %d times, want 2", len(calls))
	}
	// The build directory survives a failure so the generated source can be
	// inspected.
	kept, _ := filepath.Glob(filepath.Join(root, "build", "broken-*", "src", "main.go"))
	if len(kept) != 1 {
		t.Fatalf("the failed build's source was not kept: %v", kept)
	}
	if data, err := os.ReadFile(kept[0]); err != nil || !strings.Contains(string(data), "nothing()") {
		t.Errorf("kept source = %q, %v", data, err)
	}
}

// A toolchain that never returns holds the application's build lock, so the
// caller's deadline bounds it, offline or online.
func TestBuildGivesUpWhenTheCallerDeadlinePasses(t *testing.T) {
	for name, body := range map[string]string{
		"offline": hostFakeHang,
		"online":  hostFakeOfflineMissThenHang,
	} {
		t.Run(name, func(t *testing.T) {
			tool, _ := hostFakeGo(t, body)
			ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
			defer cancel()
			started := time.Now()
			_, err := backendhost.NewBuilder(t.TempDir(), tool, os.Environ).Build(ctx, "stalled", hostSourceFS("package main"))
			if err == nil || !strings.Contains(err.Error(), "gave up after "+applications.BackendBuildTimeout.String()) {
				t.Fatalf("build error = %v, want it to give up", err)
			}
			if elapsed := time.Since(started); elapsed > 10*time.Second {
				t.Fatalf("the deadline was not enforced: waited %s", elapsed)
			}
		})
	}

	t.Run("canceled", func(t *testing.T) {
		tool, _ := hostFakeGo(t, hostFakeHang)
		ctx, cancel := context.WithCancel(context.Background())
		timer := time.AfterFunc(300*time.Millisecond, cancel)
		defer timer.Stop()
		_, err := backendhost.NewBuilder(t.TempDir(), tool, os.Environ).Build(ctx, "stalled", hostSourceFS("package main"))
		if err == nil || !strings.Contains(err.Error(), context.Canceled.Error()) {
			t.Fatalf("build error = %v, want the cancellation", err)
		}
	})
}

// A server with no configured toolchain uses the one on PATH, then the places
// the installer puts one.
func TestBuildFindsTheToolchain(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "go")
	if _, err := backendhost.NewBuilder(t.TempDir(), missing, os.Environ).Build(
		context.Background(), "tool", hostSourceFS("package main")); err == nil ||
		!strings.Contains(err.Error(), "REMOTE_APPLICATION_GO="+missing+" is not executable") {
		t.Fatalf("build with a missing configured toolchain = %v", err)
	}

	tool, log := hostFakeGo(t, hostFakeSucceed)
	t.Setenv("PATH", filepath.Dir(tool))
	if _, err := backendhost.NewBuilder(t.TempDir(), "", os.Environ).Build(
		context.Background(), "tool", hostSourceFS("package main")); err != nil {
		t.Fatalf("build with the toolchain on PATH: %v", err)
	}
	if calls := hostFakeCalls(t, log); len(calls) != 1 {
		t.Fatalf("the toolchain on PATH ran %d times, want 1", len(calls))
	}

	// With nothing on PATH the installer's locations are tried. The toolchain is
	// never run: the build is already canceled.
	t.Setenv("PATH", t.TempDir())
	installed := false
	for _, candidate := range hostGoToolCandidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			installed = true
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := backendhost.NewBuilder(t.TempDir(), "", os.Environ).Build(ctx, "tool", hostSourceFS("package main"))
	switch {
	case installed && (err == nil || !strings.Contains(err.Error(), context.Canceled.Error())):
		t.Fatalf("build with an installed toolchain = %v, want it to reach the canceled compile", err)
	case !installed && (err == nil || !strings.Contains(err.Error(), "no Go toolchain found")):
		t.Fatalf("build with no toolchain = %v", err)
	}
}

// hostUnreadableFS refuses every read.
type hostUnreadableFS struct{}

func (hostUnreadableFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
}

func TestBuildReportsUnreadableSourcesAndUnwritableRoots(t *testing.T) {
	tool, _ := hostFakeGo(t, hostFakeSucceed)
	build := func(root, applicationID string, source fs.FS) error {
		_, err := backendhost.NewBuilder(root, tool, os.Environ).Build(context.Background(), applicationID, source)
		return err
	}
	occupied := func(name string) string {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return root
	}

	if err := build(t.TempDir(), "unreadable", hostUnreadableFS{}); err == nil || !strings.Contains(err.Error(), "read backend source") {
		t.Errorf("unreadable source = %v", err)
	}
	if err := build(occupied("build"), "blocked", hostSourceFS("package main")); err == nil {
		t.Error("a build directory that cannot be created was accepted")
	}
	if err := build(occupied("bin"), "blocked", hostSourceFS("package main")); err == nil ||
		!strings.Contains(err.Error(), "create binary directory") {
		t.Errorf("unwritable binary directory = %v", err)
	}
	// A backend directory named go.mod leaves no room for the generated one.
	if err := build(t.TempDir(), "shadowed", fstest.MapFS{
		"main.go":         {Data: []byte("package main")},
		"go.mod/notes.go": {Data: []byte("package notes")},
	}); err == nil || !strings.Contains(err.Error(), "write ") || !strings.Contains(err.Error(), filepath.Join("src", "go.mod")) {
		t.Errorf("shadowed go.mod = %v", err)
	}

	quiet, _ := hostFakeGo(t, hostFakeNoOutput)
	if _, err := backendhost.NewBuilder(t.TempDir(), quiet, os.Environ).Build(
		context.Background(), "quiet", hostSourceFS("package main")); err == nil ||
		!strings.Contains(err.Error(), "install backend binary") {
		t.Errorf("toolchain that wrote no binary = %v", err)
	}
}
