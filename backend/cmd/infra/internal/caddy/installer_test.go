package caddy

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/apt"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// releaseFixture serves a fake Caddy release for one scenario.
type releaseFixture struct {
	scenario    string
	releaseArch string
	mu          sync.Mutex
	downloads   []string
}

// packageBody is the fake .deb content the checksums describe.
var packageBody = []byte("verified Caddy package\n")

// ServeHTTP answers the latest-release redirect, its page and asset downloads.
func (f *releaseFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.downloads = append(f.downloads, r.URL.Path)
	f.mu.Unlock()
	if f.scenario == "download-failure" {
		http.Error(w, "gone", http.StatusNotFound)
		return
	}
	sum := sha512.Sum512(packageBody)
	checksum := hex.EncodeToString(sum[:])
	switch {
	case strings.HasSuffix(r.URL.Path, "/releases/latest"):
		switch f.scenario {
		case "no-release":
			fmt.Fprint(w, "no redirect")
		case "invalid-release":
			http.Redirect(w, r, "/caddyserver/caddy/releases/tag/v2.11.7-beta.1", http.StatusFound)
		default:
			http.Redirect(w, r, "/caddyserver/caddy/releases/tag/v2.11.7", http.StatusFound)
		}
	case strings.Contains(r.URL.Path, "/releases/tag/"):
		fmt.Fprint(w, "release page")
	case strings.HasSuffix(r.URL.Path, "_checksums.txt"):
		line := fmt.Sprintf("%s  caddy_2.11.7_linux_%s.deb\n", checksum, f.releaseArch)
		switch f.scenario {
		case "missing-checksum":
			line = ""
		case "duplicate-checksum":
			line += line
		}
		fmt.Fprint(w, line)
	case strings.HasSuffix(r.URL.Path, ".deb"):
		if f.scenario == "corrupt-package" {
			fmt.Fprint(w, "corrupt\n")
		} else {
			w.Write(packageBody)
		}
	default:
		http.NotFound(w, r)
	}
}

// installCaddy runs Install against the fixture and reports the APT install
// command, if any.
func installCaddy(t *testing.T, fixture *releaseFixture, debArch string) (string, []string, error) {
	t.Helper()
	server := httptest.NewServer(fixture)
	defer server.Close()

	runner := hosttest.New(t)
	runner.On("dpkg --print-architecture").Return(debArch + "\n")
	runner.On("dpkg-deb --field").Do(func(c host.Command) (string, error) {
		switch c.Args[2] {
		case "Package":
			if fixture.scenario == "wrong-package" {
				return "other\n", nil
			}
			return "caddy\n", nil
		case "Version":
			if fixture.scenario == "wrong-version" {
				return "2.11.6\n", nil
			}
			return "2.11.7\n", nil
		case "Architecture":
			if fixture.scenario == "wrong-architecture" {
				return "other\n", nil
			}
			return debArch + "\n", nil
		}
		return "", &host.ExitError{Code: 1}
	})
	var install string
	runner.On("/usr/bin/apt-get install").Do(func(c host.Command) (string, error) {
		install = c.String()
		if fixture.scenario == "install-failure" {
			return "", &host.ExitError{Code: 100}
		}
		info, err := os.Stat(c.Args[len(c.Args)-1])
		if err != nil || info.Size() == 0 {
			return "", &host.ExitError{Code: 1}
		}
		if info, err := os.Stat(c.Args[len(c.Args)-1][:strings.LastIndex(c.Args[len(c.Args)-1], "/")]); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("work directory is not readable by APT's sandbox")
		}
		return "", nil
	})
	runner.On("caddy version").Do(func(host.Command) (string, error) {
		if fixture.scenario == "installed-version-mismatch" {
			return "v2.11.6 hash\n", nil
		}
		return "v2.11.7 hash\n", nil
	})

	var out bytes.Buffer
	installer := NewInstaller(runner, host.Console{Out: &out, Err: &out}, apt.New(runner, host.Console{Out: &out, Err: &out}))
	installer.LatestRelease = server.URL + "/caddyserver/caddy/releases/latest"
	installer.DownloadBase = server.URL + "/caddyserver/caddy/releases/download"
	installer.Retries = 0
	err := installer.Install(context.Background())
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	return install, append([]string(nil), fixture.downloads...), err
}

func TestInstallEveryArchitecture(t *testing.T) {
	for debArch, releaseArch := range map[string]string{
		"amd64": "amd64", "arm64": "arm64", "armhf": "armv7", "armel": "armv5",
		"ppc64el": "ppc64le", "riscv64": "riscv64", "s390x": "s390x",
	} {
		t.Run(debArch, func(t *testing.T) {
			fixture := &releaseFixture{scenario: "success", releaseArch: releaseArch}
			install, downloads, err := installCaddy(t, fixture, debArch)
			if err != nil {
				t.Fatalf("fresh install: %v", err)
			}
			if !strings.Contains(install, "caddy_2.11.7_linux_"+releaseArch+".deb") {
				t.Errorf("installed %q", install)
			}
			if !containsPrefix(downloads, "/caddyserver/caddy/releases/download/v2.11.7/") {
				t.Errorf("unexpected download source: %v", downloads)
			}
			packagePath := install[strings.LastIndex(install, " ")+1:]
			if _, err := os.Stat(packagePath); err == nil {
				t.Error("downloaded package survived cleanup")
			}
		})
	}
}

func TestInstallRefusesUnverifiedReleases(t *testing.T) {
	for _, scenario := range []string{
		"no-release", "invalid-release", "download-failure", "missing-checksum", "duplicate-checksum",
		"corrupt-package", "wrong-package", "wrong-version", "wrong-architecture",
		"install-failure", "installed-version-mismatch",
	} {
		t.Run(scenario, func(t *testing.T) {
			fixture := &releaseFixture{scenario: scenario, releaseArch: "amd64"}
			install, _, err := installCaddy(t, fixture, "amd64")
			if err == nil {
				t.Fatalf("accepted %s", scenario)
			}
			if scenario != "installed-version-mismatch" && scenario != "install-failure" && install != "" {
				t.Errorf("%s installed an unverified package", scenario)
			}
		})
	}
}

func TestInstallRefusesUnsupportedArchitecture(t *testing.T) {
	fixture := &releaseFixture{scenario: "success", releaseArch: "amd64"}
	_, downloads, err := installCaddy(t, fixture, "unsupported")
	if err == nil || !strings.Contains(err.Error(), "Unsupported Caddy package architecture: unsupported") {
		t.Fatalf("err = %v", err)
	}
	if len(downloads) != 0 {
		t.Errorf("unsupported architecture downloaded assets: %v", downloads)
	}
}

// containsPrefix reports whether any value starts with prefix.
func containsPrefix(values []string, prefix string) bool {
	for _, value := range values {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}
