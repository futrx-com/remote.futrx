package tests

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

func TestLoadApplicationDiscoversDefaultInfrastructure(t *testing.T) {
	catalog := minimalCatalog(`{
		"name": "Example",
		"version": "1.0.0",
		"scopes": ["project"]
	}`)
	wantScript := []byte("#!/usr/bin/env bash\ntrue\n")
	catalog["applications/example/infra/install.sh"] = &fstest.MapFile{Data: wantScript}

	application, script, err := catalogLoadOne(catalog, "example")
	if err != nil {
		t.Fatalf("load application: %v", err)
	}
	if application.Install != "infra/install.sh" {
		t.Errorf("install path = %q, want inferred default", application.Install)
	}
	if !bytes.Equal(script, wantScript) {
		t.Errorf("script = %q, want %q", script, wantScript)
	}
}

func TestLoadApplicationReadsEditableJSONDefaultFromItsInfraFile(t *testing.T) {
	catalog := minimalCatalog(`{
		"name": "Example", "version": "1", "scopes": ["project"],
		"env": [{"key": "SETTINGS_JSON", "format": "json", "defaultFile": "infra/settings.json"}]
	}`)
	catalog["applications/example/infra/install.sh"] = &fstest.MapFile{Data: []byte("true\n")}
	catalog["applications/example/infra/settings.json"] = &fstest.MapFile{Data: []byte("{\"editor.fontSize\": 16}\n")}
	application, _, err := catalogLoadOne(catalog, "example")
	if err != nil {
		t.Fatal(err)
	}
	if len(application.Env) != 1 || application.Env[0].Default != "{\"editor.fontSize\": 16}\n" || application.Env[0].DefaultFile != "" {
		t.Fatalf("resolved install setting = %+v", application.Env)
	}
	for _, invalid := range []string{"../other/application.json", "ui/settings.json", "infra/missing.json"} {
		manifest := `{"name":"Example","version":"1","scopes":["project"],"env":[{"key":"SETTINGS_JSON","format":"json","defaultFile":"` + invalid + `"}]}`
		catalog["applications/example/application.json"] = &fstest.MapFile{Data: []byte(manifest)}
		if _, _, err := catalogLoadOne(catalog, "example"); err == nil {
			t.Errorf("accepted invalid defaultFile %q", invalid)
		}
	}
}

func TestLoadApplicationAllowsNoInfrastructure(t *testing.T) {
	catalog := minimalCatalog(`{
		"name": "Example",
		"version": "1.0.0",
		"scopes": ["project"]
	}`)
	catalog["applications/example/skills/example/SKILL.md"] = &fstest.MapFile{Data: []byte("# Example\n")}

	application, script, err := catalogLoadOne(catalog, "example")
	if err != nil {
		t.Fatalf("load application: %v", err)
	}
	if application.Install != "" {
		t.Errorf("install path = %q, want none", application.Install)
	}
	if script != nil {
		t.Errorf("script = %q, want nil", script)
	}
}

func TestLoadApplicationGeneratesContainerInstallScript(t *testing.T) {
	catalog := minimalCatalog(`{
		"name": "Example",
		"version": "2.0.0",
		"scopes": ["project"]
	}`)
	catalog["applications/example/backend/container/cmd/example-agent/main.go"] = &fstest.MapFile{
		Data: []byte("package main\nfunc main() {}\n"),
	}

	application, script, err := catalogLoadOne(catalog, "example")
	if err != nil {
		t.Fatalf("load application: %v", err)
	}
	if application.Container == nil || !application.NeedsContainer() {
		t.Fatalf("container capability = %+v", application.Container)
	}
	if application.Install != "" {
		t.Errorf("generated install unexpectedly claims an infra path: %q", application.Install)
	}
	if !strings.Contains(string(script), "APP_BUILD_VERSION='2.0.0+") ||
		!strings.Contains(string(script), "./cmd/example-agent") {
		t.Fatalf("generated install script is missing build metadata or command:\n%s", script)
	}
}

func TestLoadApplicationPrependsContainerBuildToCustomInstall(t *testing.T) {
	catalog := minimalCatalog(`{
		"name": "Example",
		"version": "1.0.0",
		"scopes": ["project"]
	}`)
	catalog["applications/example/backend/container/main.go"] = &fstest.MapFile{Data: []byte("package main\nfunc main() {}\n")}
	catalog["applications/example/infra/install.sh"] = &fstest.MapFile{Data: []byte("echo custom-install\n")}

	application, script, err := catalogLoadOne(catalog, "example")
	if err != nil {
		t.Fatal(err)
	}
	if application.Install != applications.DefaultInstallScript {
		t.Fatalf("install path = %q", application.Install)
	}
	generatedAt := bytes.Index(script, []byte("APP_BUILD_VERSION="))
	customAt := bytes.Index(script, []byte("echo custom-install"))
	if generatedAt < 0 || customAt < 0 || generatedAt >= customAt {
		t.Fatalf("container build was not prepended to custom install script")
	}
}

func TestLoadApplicationRejectsInvalidInfrastructureOverrides(t *testing.T) {
	for _, tc := range []struct {
		name     string
		install  string
		wantText string
	}{
		{"outside infra", "install.sh", "install script must be inside infra/"},
		{"missing explicit script", "infra/custom.sh", `read install script "infra/custom.sh"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := minimalCatalog(`{
				"name": "Example",
				"version": "1.0.0",
				"scopes": ["project"],
				"install": "` + tc.install + `"
			}`)

			_, _, err := catalogLoadOne(catalog, "example")
			if err == nil || !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("load error = %v, want text %q", err, tc.wantText)
			}
		})
	}
}

func TestLoadApplicationRunsPreinstallBeforeTheContainerBuild(t *testing.T) {
	catalog := minimalCatalog(`{
		"name": "Example",
		"version": "1.0.0",
		"scopes": ["project"],
		"preinstall": "infra/preinstall.sh"
	}`)
	catalog["applications/example/backend/container/main.go"] = &fstest.MapFile{Data: []byte("package main\nfunc main() {}\n")}
	catalog["applications/example/infra/install.sh"] = &fstest.MapFile{Data: []byte("echo custom-install\n")}
	catalog["applications/example/infra/preinstall.sh"] = &fstest.MapFile{Data: []byte("echo retire-previous\n")}

	application, script, err := catalogLoadOne(catalog, "example")
	if err != nil {
		t.Fatal(err)
	}
	if application.Preinstall != "infra/preinstall.sh" {
		t.Fatalf("preinstall path = %q", application.Preinstall)
	}
	preinstallAt := bytes.Index(script, []byte("echo retire-previous"))
	generatedAt := bytes.Index(script, []byte("APP_BUILD_VERSION="))
	customAt := bytes.Index(script, []byte("echo custom-install"))
	if preinstallAt < 0 || generatedAt < 0 || customAt < 0 || preinstallAt >= generatedAt || generatedAt >= customAt {
		t.Fatalf("want preinstall, then container build, then custom install:\n%s", script)
	}
}

// A preinstall script is its own program: ending it early must not end the
// install, but failing it must stop the install before anything is replaced.
func TestPreinstallRunsInItsOwnShell(t *testing.T) {
	install := "test -z \"${FOO:-}\"\necho installed\n"
	scriptWith := func(t *testing.T, preinstall string) []byte {
		t.Helper()
		manifest := `{"name": "Example", "version": "1.0.0", "scopes": ["project"]}`
		catalog := minimalCatalog(manifest)
		if preinstall != "" {
			catalog = minimalCatalog(`{"name": "Example", "version": "1.0.0", "scopes": ["project"], "preinstall": "infra/preinstall.sh"}`)
			catalog["applications/example/infra/preinstall.sh"] = catalogFile(preinstall)
		}
		catalog["applications/example/infra/install.sh"] = catalogFile(install)
		_, script, err := catalogLoadOne(catalog, "example")
		if err != nil {
			t.Fatal(err)
		}
		return script
	}
	for _, tc := range []struct {
		name, preinstall, want string
		fails                  bool
	}{
		{"exit ends only the preinstall", "echo retired\nexit 0\necho unreachable", "retired\ninstalled\n", false},
		{"shell state does not leak", "set +e\ncd /\nFOO=1", "installed\n", false},
		{"failure stops the install", "echo retiring\nfalse", "retiring\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := scriptWith(t, tc.preinstall)
			output, err := exec.Command("bash", "-c", string(script)).Output()
			if (err != nil) != tc.fails || string(output) != tc.want {
				t.Fatalf("output %q, err %v; want %q, fails=%v", output, err, tc.want, tc.fails)
			}
		})
	}
	if script := scriptWith(t, ""); string(script) != install {
		t.Fatalf("no preinstall changed the script: %q", script)
	}
}

func TestLoadApplicationRejectsInvalidPreinstallScripts(t *testing.T) {
	for _, tc := range []struct {
		name, preinstall, wantText string
		provisioned                bool
	}{
		{"outside infra", "preinstall.sh", "preinstall script must be inside infra/", true},
		{"missing", "infra/missing.sh", `read preinstall script "infra/missing.sh"`, true},
		{"nothing to provision", "infra/preinstall.sh", "preinstall script requires a provisioned application", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := minimalCatalog(`{
				"name": "Example",
				"version": "1.0.0",
				"scopes": ["project"],
				"preinstall": "` + tc.preinstall + `"
			}`)
			catalog["applications/example/infra/preinstall.sh"] = &fstest.MapFile{Data: []byte("true\n")}
			if tc.provisioned {
				catalog["applications/example/infra/install.sh"] = &fstest.MapFile{Data: []byte("true\n")}
			}
			if _, _, err := catalogLoadOne(catalog, "example"); err == nil || !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("error = %v, want %q", err, tc.wantText)
			}
		})
	}
}
