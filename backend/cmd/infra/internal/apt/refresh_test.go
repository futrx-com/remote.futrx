package apt

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// The scenarios below are the ones infra/tests/host-apt-test.sh covered for
// the shell wrapper this package replaced.

const (
	// caddy402 is APT's report of Cloudsmith refusing the Caddy repository.
	caddy402 = "E: Failed to fetch https://dl.cloudsmith.io/public/caddy/stable/deb/debian/dists/any-version/InRelease  402  Payment Required [IP: 192.0.2.1 443]\n" +
		"E: The repository 'https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version InRelease' is no longer signed.\n"
	// caddySignature is a genuine signature failure of the Caddy repository.
	caddySignature = "E: GPG error: https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version InRelease: signatures were invalid: BADSIG\n"
	// other402 is a 402 from a repository that is not Caddy's.
	other402 = "E: Failed to fetch https://custom.example/apt/dists/stable/InRelease  402 Payment Required\n"
	// otherOutage is an unrelated repository failing during the retry.
	otherOutage = "E: Failed to fetch https://archive.ubuntu.com/ubuntu/dists/noble/InRelease  Connection timed out\n"
	// stderrTail is how much standard error host.Exec keeps in an ExitError.
	stderrTail = 4096
)

// aptHost is a scripted host with sources under a temporary directory.
type aptHost struct {
	t       *testing.T
	dir     string
	runner  *hosttest.Runner
	calls   []host.Command
	view    map[string]string
	viewDir string
	strict  string
	retry   string
}

// newAPTHost returns a host whose strict refresh fails with strict (or
// succeeds when empty), whose retry fails with retry (or succeeds), and
// whose Caddy runs when caddyUsable.
func newAPTHost(t *testing.T, strict, retry string, caddyUsable bool) *aptHost {
	t.Helper()
	h := &aptHost{t: t, dir: t.TempDir(), runner: hosttest.New(t), strict: strict, retry: retry}
	writeSource(t, h.list(), "deb [signed-by=/ubuntu.gpg] https://archive.ubuntu.com/ubuntu noble main\n"+
		"deb [signed-by=/caddy.gpg] http://dl.cloudsmith.io/public/caddy/stable/deb/debian/ any-version main\n"+
		"# Documentation https://dl.cloudsmith.io/public/caddy/stable/deb/debian\n")
	writeSource(t, filepath.Join(h.parts(), "caddy-stable.list"), "# Keep operator comments.\n"+
		"  deb [signed-by=/caddy.gpg arch=amd64] https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version main\n"+
		"deb-src https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version main\n"+
		"deb [signed-by=/custom.gpg] https://custom.example/apt stable main\n")
	writeSource(t, filepath.Join(h.parts(), "mixed.sources"), "Types: deb deb-src\n"+
		"URIs: https://dl.cloudsmith.io/public/caddy/stable/deb/debian\n"+
		"Suites: any-version\nComponents: main\nSigned-By: /caddy.gpg\n\n"+
		"Types: deb\n"+
		"URIs: https://dl.cloudsmith.io/public/caddy/stable/deb/debian\n"+
		"# A comment inside a continued URI field must not hide the other source.\n"+
		" https://archive.ubuntu.com/ubuntu https://custom.example/deb822\n"+
		"Suites: noble\nComponents: main\nSigned-By: /custom-deb822.gpg\n")
	h.runner.On("apt-config shell").Return("source_list='" + h.list() + "'\nsource_parts='" + h.parts() + "/'\n")
	if caddyUsable {
		h.runner.Have("caddy")
	}
	h.runner.On("caddy version").Return("v2.11.4\n")
	h.runner.On("/usr/bin/apt-get").Do(h.aptGet)
	return h
}

// aptGet records an apt-get run and answers like the scenario's APT.
func (h *aptHost) aptGet(c host.Command) (string, error) {
	h.calls = append(h.calls, c)
	if !contains(c.Args, strictErrors) {
		h.t.Errorf("refresh is not strict: %v", c.Args)
	}
	if !contains(c.Env, "LC_ALL=C") {
		h.t.Errorf("refresh output is localized: %v", c.Env)
	}
	if list := option(c.Args, "Dir::Etc::sourcelist"); list != "" {
		h.viewDir = filepath.Dir(list)
		h.view = readTree(h.t, h.viewDir)
		if h.retry != "" {
			return "", failAPT(c, h.retry)
		}
		return "", nil
	}
	if h.strict != "" {
		return "", failAPT(c, h.strict)
	}
	return "Reading package lists...\n", nil
}

// failAPT fails c like host.Exec does: the command's standard error copy
// receives all of stderr, the ExitError only its last stderrTail bytes.
func failAPT(c host.Command, stderr string) error {
	if c.Stderr != nil {
		_, _ = c.Stderr.Write([]byte(stderr))
	}
	if len(stderr) > stderrTail {
		stderr = stderr[len(stderr)-stderrTail:]
	}
	return &host.ExitError{Code: 100, Stderr: stderr}
}

// refresh runs `apt-get update -qq` and returns its output and error.
func (h *aptHost) refresh() (string, error) {
	console, out := testConsole()
	err := New(h.runner, console).Get(context.Background(), "update", "-qq")
	return out.String(), err
}

// assertHostUnchanged fails when the host's sources changed or the view
// outlived the refresh.
func (h *aptHost) assertHostUnchanged(before map[string]string) {
	h.t.Helper()
	after := readTree(h.t, filepath.Join(h.dir, "etc"))
	if len(after) != len(before) {
		h.t.Fatalf("host sources = %v, want %v", after, before)
	}
	for name, content := range before {
		if after[name] != content {
			h.t.Errorf("host source %s was modified:\n%s", name, after[name])
		}
	}
	if h.viewDir != "" {
		if _, err := os.Stat(h.viewDir); !os.IsNotExist(err) {
			h.t.Errorf("temporary sources survived at %s", h.viewDir)
		}
	}
}

// list is the host's sources.list.
func (h *aptHost) list() string {
	return filepath.Join(h.dir, "etc", "sources.list")
}

// parts is the host's sources.list.d.
func (h *aptHost) parts() string {
	return filepath.Join(h.dir, "etc", "sources.list.d")
}

func TestRefreshUsesTheHostSourcesWhenHealthy(t *testing.T) {
	h := newAPTHost(t, "", "", true)
	before := readTree(t, filepath.Join(h.dir, "etc"))
	if out, err := h.refresh(); err != nil {
		t.Fatalf("healthy refresh failed: %v\n%s", err, out)
	}
	if len(h.calls) != 1 || h.view != nil {
		t.Fatalf("healthy refresh retried or filtered: %v", h.calls)
	}
	h.assertHostUnchanged(before)
}

func TestRefreshRecoversFromCaddy402WithAnInstalledCaddy(t *testing.T) {
	h := newAPTHost(t, caddy402, "", true)
	before := readTree(t, filepath.Join(h.dir, "etc"))
	out, err := h.refresh()
	if err != nil {
		t.Fatalf("installed Caddy did not recover: %v\n%s", err, out)
	}
	if len(h.calls) != 2 {
		t.Fatalf("calls = %d, want a strict retry", len(h.calls))
	}
	if !strings.Contains(out, "Host source files are unchanged") {
		t.Errorf("recovery was not reported:\n%s", out)
	}
	retry := h.calls[1].Args
	if !contains(retry, "APT::Get::List-Cleanup=false") || retry[len(retry)-2] != "update" {
		t.Errorf("retry = %v", retry)
	}

	// Only Caddy's URI disappears; custom sources and signature settings
	// survive.
	list := h.view["sources.list"]
	parts := h.view["sources.list.d/caddy-stable.list"]
	mixed := h.view["sources.list.d/mixed.sources"]
	for _, want := range []struct{ file, text string }{
		{list, "https://archive.ubuntu.com/ubuntu noble main"},
		{parts, "# Keep operator comments."},
		{parts, "deb [signed-by=/custom.gpg] https://custom.example/apt stable main"},
		{mixed, "URIs: https://archive.ubuntu.com/ubuntu https://custom.example/deb822"},
		{mixed, "Signed-By: /custom-deb822.gpg"},
	} {
		if !strings.Contains(want.file, want.text) {
			t.Errorf("view lost %q:\n%s", want.text, want.file)
		}
	}
	for name, content := range h.view {
		for _, line := range strings.Split(content, "\n") {
			active := strings.HasPrefix(strings.TrimSpace(line), "deb") || strings.HasPrefix(line, "URIs:")
			if active && strings.Contains(line, "dl.cloudsmith.io") {
				t.Errorf("view %s still uses Caddy's repository: %q", name, line)
			}
		}
	}
	h.assertHostUnchanged(before)
}

func TestRefreshFinds402BeyondTheStderrTail(t *testing.T) {
	// More warnings follow the 402 report than an ExitError keeps.
	noise := strings.Repeat("W: https://custom.example/apt/dists/stable/InRelease: Key is stored in legacy trusted.gpg keyring\n", 64)
	h := newAPTHost(t, caddy402+noise, "", true)
	if out, err := h.refresh(); err != nil {
		t.Fatalf("a 402 early in standard error was missed: %v\n%s", err, out)
	}
	if len(h.calls) != 2 {
		t.Fatalf("calls = %d, want a strict retry", len(h.calls))
	}
}

func TestRefreshFailuresThatStayFatal(t *testing.T) {
	for name, tc := range map[string]struct {
		strict, retry string
		caddyUsable   bool
		calls         int
	}{
		"missing caddy":   {strict: caddy402, calls: 1},
		"signature":       {strict: caddySignature, caddyUsable: true, calls: 1},
		"mixed signature": {strict: caddySignature + caddy402, caddyUsable: true, calls: 1},
		"other 402":       {strict: other402, caddyUsable: true, calls: 1},
		"retry fails":     {strict: caddy402, retry: otherOutage, caddyUsable: true, calls: 2},
	} {
		t.Run(name, func(t *testing.T) {
			h := newAPTHost(t, tc.strict, tc.retry, tc.caddyUsable)
			before := readTree(t, filepath.Join(h.dir, "etc"))
			out, err := h.refresh()
			if host.Exit(err) != 100 {
				t.Fatalf("err = %v, want apt-get's status 100\n%s", err, out)
			}
			if len(h.calls) != tc.calls {
				t.Errorf("calls = %d, want %d", len(h.calls), tc.calls)
			}
			h.assertHostUnchanged(before)
		})
	}
}

func TestRefreshRefusesToDropSourcesItCannotIdentify(t *testing.T) {
	h := newAPTHost(t, caddy402, "", true)
	for _, path := range []string{h.list(), filepath.Join(h.parts(), "caddy-stable.list"), filepath.Join(h.parts(), "mixed.sources")} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		writeSource(t, path, strings.ReplaceAll(string(data), "dl.cloudsmith.io/public/caddy/stable/deb/debian", "operator.example/caddy"))
	}
	before := readTree(t, filepath.Join(h.dir, "etc"))
	out, err := h.refresh()
	if err == nil {
		t.Fatal("an unknown source layout was accepted")
	}
	if len(h.calls) != 1 {
		t.Errorf("an unknown layout retried")
	}
	if !strings.Contains(out, isolationFailure) {
		t.Errorf("output = %q", out)
	}
	h.assertHostUnchanged(before)
}

func TestGetRecognizesUpdateAmongOptions(t *testing.T) {
	for args, want := range map[string]bool{
		"update -qq":              true,
		"-o X=Y update":           true,
		"-y install update-notif": false,
		"install -y jq":           false,
		"clean":                   false,
	} {
		if got := updates(strings.Fields(args)); got != want {
			t.Errorf("updates(%q) = %v, want %v", args, got, want)
		}
	}
}

// writeSource writes a source file and its parents.
func writeSource(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readTree returns every regular file under dir by relative path.
func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(dir, path)
		files[relative] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// option returns the value of `-o name=value` among args.
func option(args []string, name string) string {
	for _, arg := range args {
		if value, ok := strings.CutPrefix(arg, name+"="); ok {
			return value
		}
	}
	return ""
}

// contains reports whether values includes value.
func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
