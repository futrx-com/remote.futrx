package apt

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

func TestGetPassesPackageCommandsThrough(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("/usr/bin/apt-get install -y -qq jq")
	console, _ := testConsole()
	if err := New(runner, console).Get(context.Background(), "install", "-y", "-qq", "jq"); err != nil {
		t.Fatal(err)
	}
	if calls := runner.Calls(); len(calls) != 1 {
		t.Fatalf("calls = %v", calls)
	}
}

func TestInstallMissingInstallsOnlyMissingPackages(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("dpkg-query -W -f=${Status} git").Return("install ok installed")
	runner.On("dpkg-query -W -f=${Status} jq").Fail(1, "no packages found matching jq")
	runner.On("dpkg-query -W -f=${Status} tmux").Return("deinstall ok config-files")
	runner.On("/usr/bin/apt-get install -y -qq jq tmux")
	console, _ := testConsole()
	if err := New(runner, console).InstallMissing(context.Background(), "git", "jq", "tmux"); err != nil {
		t.Fatal(err)
	}
	if !runner.Ran("/usr/bin/apt-get install -y -qq jq tmux") || runner.Ran("/usr/bin/apt-get -o") {
		t.Fatalf("calls = %v", runner.Calls())
	}
}

func TestRefreshUpdatesStrictly(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("/usr/bin/apt-get -o APT::Update::Error-Mode=any update -qq")
	console, _ := testConsole()
	if err := New(runner, console).Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls := runner.Calls(); len(calls) != 1 {
		t.Fatalf("calls = %v", calls)
	}
}

func TestInstallMissingSkipsAPTWhenEverythingIsInstalled(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("dpkg-query -W").Return("install ok installed")
	console, _ := testConsole()
	if err := New(runner, console).InstallMissing(context.Background(), "git", "jq"); err != nil {
		t.Fatal(err)
	}
	if runner.Ran("/usr/bin/apt-get") {
		t.Fatalf("refreshed a converged host: %v", runner.Calls())
	}
}

func TestInstallNodeSourceRoutesAPTThroughTheShim(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("echo setup\n"))
	}))
	defer server.Close()

	runner := hosttest.New(t)
	var shim string
	var pathEnv string
	runner.On("bash ").Do(func(c host.Command) (string, error) {
		if strings.HasSuffix(c.Args[0], "setup.sh") {
			dir := filepath.Dir(c.Args[0])
			data, err := os.ReadFile(filepath.Join(dir, "apt-get"))
			if err != nil {
				t.Fatal(err)
			}
			info, _ := os.Stat(filepath.Join(dir, "apt-get"))
			if info.Mode().Perm() != 0o755 {
				t.Errorf("shim mode = %v", info.Mode())
			}
			shim = string(data)
			for _, entry := range c.Env {
				if strings.HasPrefix(entry, "PATH=") {
					pathEnv = entry
				}
			}
			if !strings.HasPrefix(pathEnv, "PATH="+dir+":") {
				t.Errorf("PATH = %q, want the shim directory first", pathEnv)
			}
		}
		return "", nil
	})
	runner.On("/usr/bin/apt-get install -y -qq nodejs")
	console, _ := testConsole()
	a := New(runner, console, "/opt/remote futrx/backend/remote-infra", "apt-get")
	a.SetupURL = server.URL
	if err := a.InstallNodeSource(context.Background(), "24"); err != nil {
		t.Fatal(err)
	}
	want := "#!/usr/bin/env bash\nexec /opt/remote\\ futrx/backend/remote-infra apt-get \"$@\"\n"
	if shim != want {
		t.Errorf("shim = %q, want %q", shim, want)
	}
	calls := runner.Calls()
	if last := calls[len(calls)-1]; last != "/usr/bin/apt-get install -y -qq nodejs" {
		t.Errorf("last call = %q", last)
	}
}

func TestInstallNodeSourceStopsOnDownloadFailure(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	runner := hosttest.New(t)
	a := APT{Runner: runner, Shim: []string{"/x/remote-infra", "apt-get"}, SetupURL: server.URL}
	if err := a.InstallNodeSource(context.Background(), "24"); err == nil {
		t.Fatal("a failed download was accepted")
	}
	if len(runner.Calls()) != 0 {
		t.Errorf("ran %v after a failed download", runner.Calls())
	}
}

func TestEnsureNodeKeepsQualifyingRuntime(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("node -p process.versions.node").Return("24.25.0\n")
	runner.On("dpkg --compare-versions 24.25.0 ge 24.24.0")
	runner.On("node -v").Return("v24.25.0\n")
	runner.On("npm -v").Return("11.0.0\n")
	var out bytes.Buffer
	a := New(runner, host.Console{Out: &out, Err: &out}, "/x/remote-infra", "apt-get")
	if err := a.EnsureNode(context.Background(), host.Console{Out: &out, Err: &out}, "24", "24.24.0"); err != nil {
		t.Fatal(err)
	}
	if runner.Ran("bash ") || runner.Ran("/usr/bin/apt-get") {
		t.Errorf("reinstalled a qualifying runtime: %v", runner.Calls())
	}
	if !strings.Contains(out.String(), "node v24.25.0  npm 11.0.0") {
		t.Errorf("output = %q", out.String())
	}
}

func TestEnsureNodeInstallsAndRechecks(t *testing.T) {
	for name, tc := range map[string]struct {
		before, after string
		belowMin      bool
		wantErr       bool
	}{
		"missing":       {before: "", after: "24.25.0"},
		"wrong major":   {before: "22.1.0", after: "24.25.0"},
		"below minimum": {before: "24.1.0", after: "24.25.0", belowMin: true},
		"still missing": {before: "", after: "", wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
			defer server.Close()
			runner := hosttest.New(t)
			installed := false
			runner.On("node -p process.versions.node").Do(func(host.Command) (string, error) {
				version := tc.before
				if installed {
					version = tc.after
				}
				if version == "" {
					return "", &host.ExitError{Code: 127}
				}
				return version + "\n", nil
			})
			runner.On("dpkg --compare-versions").Do(func(c host.Command) (string, error) {
				if c.Args[1] == "24.1.0" {
					return "", &host.ExitError{Code: 1}
				}
				return "", nil
			})
			runner.On("bash ")
			runner.On("/usr/bin/apt-get install -y -qq nodejs").Do(func(host.Command) (string, error) {
				installed = true
				return "", nil
			})
			runner.On("node -v").Return("v24.25.0\n")
			runner.On("npm -v").Return("11.0.0\n")
			var out bytes.Buffer
			a := APT{Runner: runner, Shim: []string{"/x/remote-infra", "apt-get"}, SetupURL: server.URL}
			err := a.EnsureNode(context.Background(), host.Console{Out: &out, Err: &out}, "24", "24.24.0")
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "Node 24.x >=24.24.0 is required") {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !installed {
				t.Error("did not install Node")
			}
			if !strings.Contains(out.String(), "Installing Node 24.x (>=24.24.0) from NodeSource") {
				t.Errorf("output = %q", out.String())
			}
		})
	}
}

// testConsole returns a console writing to one buffer.
func testConsole() (host.Console, *bytes.Buffer) {
	var out bytes.Buffer
	return host.Console{Out: &out, Err: &out}, &out
}
