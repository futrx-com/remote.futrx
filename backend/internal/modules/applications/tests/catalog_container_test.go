package tests

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

func TestContainerGoBootstrap(t *testing.T) {
	for _, tc := range []struct {
		name, mode, existing string
		wantCalls            int
		wantError            bool
	}{
		{"verified module ZIP", "valid", "", 1, false},
		{"connection failure stops without retry", "network", "old toolchain", 1, true},
		{"stalled connection stops without retry", "stall", "old toolchain", 1, true},
		{"corrupt download preserves old toolchain", "corrupt", "old toolchain", 1, true},
		{"interrupted publication restores old toolchain", "interrupt", "old toolchain", 1, true},
		{"matching toolchain needs no network", "valid", "go" + applications.ContainerGoVersion + " linux/amd64", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, pins, environment, log := goBootstrapFixture(t, tc.mode)
			if tc.existing != "" {
				writeBootstrapExecutable(t, filepath.Join(root, "bin/go"), "#!/bin/sh\nprintf '%s\\n' '"+tc.existing+"'\n")
			}
			command := exec.Command("bash", "-e", "-u", "-o", "pipefail", "-s")
			command.Env = environment
			command.Stdin = strings.NewReader(service.ContainerGoBootstrap(root, pins))
			output, err := command.CombinedOutput()
			if (err != nil) != tc.wantError {
				t.Fatalf("bootstrap error=%v output=%s", err, output)
			}
			calls, _ := os.ReadFile(log)
			if got := strings.Count(string(calls), "https://"); got != tc.wantCalls {
				t.Fatalf("download attempts=%d want=%d; %s", got, tc.wantCalls, calls)
			}
			version, err := exec.Command(filepath.Join(root, "bin/go"), "version").CombinedOutput()
			if err != nil {
				t.Fatalf("installed toolchain is not executable: %v", err)
			}
			want := "go" + applications.ContainerGoVersion
			if tc.wantError {
				want = tc.existing
			}
			if !strings.Contains(string(version), want) {
				t.Fatalf("toolchain=%s want=%s", version, want)
			}
			stages, _ := filepath.Glob(filepath.Join(filepath.Dir(root), ".remote-go.*"))
			if len(stages) != 0 {
				t.Fatalf("bootstrap left staging directories: %v", stages)
			}
		})
	}
}

// goBootstrapFixture prepares a Go root, a toolchain module ZIP and its pins,
// and fake curl, dpkg, and (for mode interrupt) mv commands on PATH.
func goBootstrapFixture(t *testing.T, mode string) (string, map[string]string, []string, string) {
	t.Helper()
	for _, tool := range []string{"bash", "flock", "unzip", "sha256sum"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("shell regression requires %s", tool)
		}
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "tools")
	log := filepath.Join(dir, "curl.log")
	program := []byte("#!/bin/sh\necho 'go" + applications.ContainerGoVersion + " linux/amd64'\n")
	files := []string{"bin/go", "bin/gofmt", "pkg/tool/linux_amd64/compile"}
	var module bytes.Buffer
	zipper := zip.NewWriter(&module)
	for _, name := range files {
		header := &zip.FileHeader{Name: "golang.org/toolchain@v0.0.1-go" + applications.ContainerGoVersion + ".linux-amd64/" + name}
		header.SetMode(0644)
		file, err := zipper.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(program); err != nil {
			t.Fatal(err)
		}
	}
	if err := zipper.Close(); err != nil {
		t.Fatal(err)
	}
	modulePath := filepath.Join(dir, "go.zip")
	if err := os.WriteFile(modulePath, module.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	pin := fmt.Sprintf("%x", sha256.Sum256(module.Bytes()))
	writeBootstrapExecutable(t, filepath.Join(bin, "dpkg"), "#!/bin/sh\necho amd64\n")
	if mode == "interrupt" {
		mv, err := exec.LookPath("mv")
		if err != nil {
			t.Fatal(err)
		}
		writeBootstrapExecutable(t, filepath.Join(bin, "mv"), "#!/bin/sh\ncase \"$1\" in */unpack/golang.org/*) kill -TERM \"$PPID\"; exit 143 ;; esac\nexec "+catalogShellQuote(mv)+" \"$@\"\n")
	}
	writeBootstrapExecutable(t, filepath.Join(bin, "curl"), `#!/bin/bash
set -eu
destination=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o) destination="$2"; shift 2 ;;
    https://*) url="$1"; shift ;;
    *) shift ;;
  esac
done
printf '%s\n' "$url" >> "$CURL_LOG"
case "$FIXTURE_MODE:$url" in
  network:*) printf 'partial' > "$destination"; echo 'curl: (56) Connection reset by peer' >&2; exit 56 ;;
  stall:*) echo 'curl: (28) Operation too slow' >&2; exit 28 ;;
  corrupt:*) printf 'corrupt' > "$destination"; exit 0 ;;
esac
case "$url" in
  https://proxy.golang.org/*) cp "$FIXTURE_ZIP" "$destination" ;;
  *) exit 1 ;;
esac
`)
	environment := append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "CURL_LOG="+log,
		"FIXTURE_MODE="+mode, "FIXTURE_ZIP="+modulePath)
	return filepath.Join(dir, "Go root's directory"), map[string]string{"amd64": pin, "arm64": pin}, environment, log
}

// writeBootstrapExecutable writes an executable script at path.
func writeBootstrapExecutable(t *testing.T, path, source string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0755); err != nil {
		t.Fatal(err)
	}
}

// containerScript loads applications/<id> whose backend/container/ holds
// files and returns the generated install script.
func containerScript(t *testing.T, id, version string, files map[string]string) []byte {
	t.Helper()
	catalog := fstest.MapFS{
		"applications/" + id + "/application.json": catalogFile(`{"name": "Example", "version": "` + version + `", "scopes": ["project"]}`),
	}
	for name, contents := range files {
		catalog["applications/"+id+"/backend/container/"+name] = catalogFile(contents)
	}
	_, script, err := catalogLoadOne(catalog, id)
	if err != nil {
		t.Fatal(err)
	}
	return script
}

func TestContainerBuildScriptBuildsCommandsAndUsesMarker(t *testing.T) {
	script := string(containerScript(t, "example", "2", map[string]string{
		"cmd/agent/main.go":  validBackendMain,
		"cmd/worker/main.go": validBackendMain,
	}))
	for _, want := range []string{
		"/usr/local/lib/remote/example.build",
		"./cmd/agent",
		"./cmd/worker",
		"/usr/local/bin/agent",
		"/usr/local/bin/worker",
		"GO_VERSION=" + catalogShellQuote(applications.ContainerGoVersion),
	} {
		if !strings.Contains(script, want) {
			t.Errorf("generated script does not contain %q", want)
		}
	}
	if strings.Contains(script, `agent --version`) || strings.Contains(script, `worker --version`) {
		t.Fatal("generated script requires a application-defined --version command")
	}
}

func TestContainerBuildScriptBuildsRootProgramAsApplicationID(t *testing.T) {
	script := string(containerScript(t, "example", "1", map[string]string{"main.go": validBackendMain}))
	if !strings.Contains(script, `-o "$APP_BUILD_DIR"/'example' '.'`) {
		t.Fatalf("root build command missing from:\n%s", script)
	}
}

func TestContainerBuildScriptDoesNotConfuseMatchingCommandWithRootProgram(t *testing.T) {
	script := string(containerScript(t, "s3disk", "1", map[string]string{"cmd/s3disk/main.go": validBackendMain}))
	if !strings.Contains(script, "./cmd/s3disk") {
		t.Fatalf("named command build target missing from:\n%s", script)
	}
}

func TestContainerBuildScriptQuotesCommandPaths(t *testing.T) {
	command := "worker's tool"
	script := string(containerScript(t, "example", "1", map[string]string{"cmd/" + command + "/main.go": validBackendMain}))
	for _, want := range []string{
		catalogShellQuote("./cmd/" + command),
		catalogShellQuote("/usr/local/bin/" + command),
	} {
		if !strings.Contains(script, want) {
			t.Errorf("generated script does not contain quoted path %q", want)
		}
	}
}

func TestPackContainerSourceIsDeterministicAndSynthesizesModule(t *testing.T) {
	files := fstest.MapFS{
		"applications/example/application.json":                        catalogFile(`{"name": "Example", "version": "1", "scopes": ["project"]}`),
		"applications/example/backend/container/cmd/worker/main.go":    {Data: []byte("package main\nfunc main() {}\n")},
		"applications/example/backend/container/internal/info/info.go": {Data: []byte("package info\n")},
	}
	one, oneScript, err := catalogLoadOne(files, "example")
	if err != nil {
		t.Fatal(err)
	}
	two, twoScript, err := catalogLoadOne(files, "example")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(oneScript, twoScript) || one.Container.SourceDigest != two.Container.SourceDigest {
		t.Fatal("unchanged container source did not pack deterministically")
	}
	if !reflect.DeepEqual(one.Container.Commands, []string{"worker"}) {
		t.Fatalf("commands = %v, want worker", one.Container.Commands)
	}

	packed := catalogPayload(t, oneScript)
	module := string(packed["infra/go.mod"])
	if !strings.Contains(module, "module futrx.local/catalog/applications/example/backend/container") ||
		!strings.Contains(module, "go "+applications.ContainerGoVersion) {
		t.Fatalf("synthesized go.mod = %q", module)
	}
	if string(packed["infra/cmd/worker/main.go"]) == "" {
		t.Fatal("container command source was not packed")
	}
}

func TestPackContainerSourceKeepsUploadedModule(t *testing.T) {
	script := containerScript(t, "example", "1", map[string]string{
		"go.mod":  "module example.com/custom\n\ngo 1.24\n",
		"main.go": "package main\nfunc main() {}\n",
	})
	contents := catalogPayload(t, script)
	if got := string(contents["infra/go.mod"]); !strings.Contains(got, "example.com/custom") {
		t.Fatalf("go.mod = %q", got)
	}
}

// testPayload builds an infra payload holding one member of the given kind.
func testPayload(t *testing.T, name string, kind byte) []byte {
	t.Helper()
	var out bytes.Buffer
	compressed := gzip.NewWriter(&out)
	archive := tar.NewWriter(compressed)
	content := []byte("bundled source\n")
	h := &tar.Header{Name: name, Typeflag: kind, Mode: 0644}
	if kind == tar.TypeReg {
		h.Size = int64(len(content))
	} else {
		h.Linkname = "/etc/passwd"
	}
	if err := archive.WriteHeader(h); err != nil {
		t.Fatal(err)
	}
	if kind == tar.TypeReg {
		if _, err := archive.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// payloadCatalog is applications/example with install script and, when
// payload is non-nil, infra/payload.tar.gz.
func payloadCatalog(payload, script []byte) fstest.MapFS {
	catalog := minimalCatalog(`{"name": "Example", "version": "1", "scopes": ["project"]}`)
	catalog["applications/example/infra/install.sh"] = &fstest.MapFile{Data: script}
	if payload != nil {
		catalog["applications/example/infra/payload.tar.gz"] = &fstest.MapFile{Data: payload}
	}
	return catalog
}

func TestInfraPayloadStagesSourceAndCleansUp(t *testing.T) {
	script := []byte("printf '%s\\n' \"$APP_PACKAGE_DIR\"\ncat \"$APP_PACKAGE_DIR/infra/go.mod\"\nexit 7\n")
	_, wrapped, err := catalogLoadOne(payloadCatalog(testPayload(t, "infra/go.mod", tar.TypeReg), script), "example")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-s")
	cmd.Stdin = bytes.NewReader(wrapped)
	output, err := cmd.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 7 {
		t.Fatalf("exit: %v, output %s", err, output)
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) != 2 || lines[1] != "bundled source" {
		t.Fatalf("output: %s", output)
	}
	if _, err := os.Stat(lines[0]); !os.IsNotExist(err) {
		t.Fatalf("staging directory was not removed: %v", err)
	}
}

func TestInfraPayloadRejectsUnsafeArchives(t *testing.T) {
	refused := func(payload []byte) bool {
		_, _, err := catalogLoadOne(payloadCatalog(payload, []byte("true\n")), "example")
		return err != nil && strings.Contains(err.Error(), "infra payload")
	}
	for _, name := range []string{"../escape", "infra/../../escape", "/infra/file", "backend/main.go", "infra\\escape"} {
		if !refused(testPayload(t, name, tar.TypeReg)) {
			t.Errorf("accepted %q", name)
		}
	}
	for _, kind := range []byte{tar.TypeSymlink, tar.TypeLink} {
		if !refused(testPayload(t, "infra/link", kind)) {
			t.Errorf("accepted link kind %d", kind)
		}
	}
	payload := testPayload(t, "infra/go.mod", tar.TypeReg)
	payload[len(payload)-8] ^= 0xff
	if !refused(payload) {
		t.Error("accepted corrupt gzip checksum")
	}
}

func TestInfraPayloadLeavesLegacyScriptsUnchanged(t *testing.T) {
	original := []byte("echo original\n")
	_, got, err := catalogLoadOne(payloadCatalog(nil, original), "example")
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("legacy script changed: %s, %v", got, err)
	}
}

func TestCommandCleanupRetriesCustomHook(t *testing.T) {
	catalog, err := service.NewCatalog(fstest.MapFS{
		"applications/example/application.json":          catalogFile(`{"name":"Example","version":"1","scopes":["project"],"uninstall":"infra/uninstall.sh"}`),
		"applications/example/infra/uninstall.sh":        catalogFile("test -f allow || exit 1\nexit 0"),
		"applications/example/backend/container/main.go": catalogFile(validBackendMain),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	app, ok := catalog.Get("example")
	if !ok {
		t.Fatal("missing example")
	}
	dir := t.TempDir()
	runner := &managedRunner{newFakeRunner("project"), dir}
	installer := containerinstall.New(runner, catalog, nil)
	spec := service.InstallSpec{Application: app, Instance: applications.Instance{Scope: applications.ScopeProject, ContainerName: "project", ApplicationID: app.ID}}
	marker := filepath.Join(dir, "receipts", "example.build")
	if err := os.Mkdir(filepath.Dir(marker), 0755); err != nil {
		t.Fatal(err)
	}
	writeBinaryFixture(t, filepath.Dir(marker), "example.build", []byte("fixture"))
	run := func() error { return installer.Uninstall(t.Context(), spec) }
	if err := run(); err == nil {
		t.Fatal("ignored hook failure")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("cleanup ran before successful hook")
	}
	writeBinaryFixture(t, dir, "allow", nil)
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("exit 0 skipped generated cleanup")
	}
}
