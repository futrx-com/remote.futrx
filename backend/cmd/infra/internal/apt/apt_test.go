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

func TestGetRunsWrapper(t *testing.T) {
	runner := hosttest.New(t)
	runner.On("bash /infra/lib/host-apt.sh update -qq")
	if err := New(runner, "/infra/lib/host-apt.sh").Get(context.Background(), "update", "-qq"); err != nil {
		t.Fatal(err)
	}
	if !runner.Ran("bash /infra/lib/host-apt.sh update -qq") {
		t.Fatalf("calls = %v", runner.Calls())
	}
}

func TestInstallNodeSourceRoutesAPTThroughWrapper(t *testing.T) {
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
	a := APT{Runner: runner, Script: "/opt/remote futrx/infra/lib/host-apt.sh", SetupURL: server.URL}
	if err := a.InstallNodeSource(context.Background(), "24"); err != nil {
		t.Fatal(err)
	}
	want := "#!/usr/bin/env bash\nexec bash /opt/remote\\ futrx/infra/lib/host-apt.sh \"$@\"\n"
	if shim != want {
		t.Errorf("shim = %q, want %q", shim, want)
	}
	calls := runner.Calls()
	if last := calls[len(calls)-1]; last != "bash /opt/remote futrx/infra/lib/host-apt.sh install -y -qq nodejs" {
		t.Errorf("last call = %q", last)
	}
}

func TestInstallNodeSourceStopsOnDownloadFailure(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	runner := hosttest.New(t)
	a := APT{Runner: runner, Script: "/x/host-apt.sh", SetupURL: server.URL}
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
	a := New(runner, "/x/host-apt.sh")
	if err := a.EnsureNode(context.Background(), host.Console{Out: &out, Err: &out}, "24", "24.24.0"); err != nil {
		t.Fatal(err)
	}
	if runner.Ran("bash ") {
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
			runner.On("bash ").Do(func(c host.Command) (string, error) {
				if c.Args[len(c.Args)-1] == "nodejs" {
					installed = true
				}
				return "", nil
			})
			runner.On("node -v").Return("v24.25.0\n")
			runner.On("npm -v").Return("11.0.0\n")
			var out bytes.Buffer
			a := APT{Runner: runner, Script: "/x/host-apt.sh", SetupURL: server.URL}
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
