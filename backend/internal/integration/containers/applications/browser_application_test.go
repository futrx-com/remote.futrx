package applications

import (
	"os/exec"
	"strings"
	"testing"
)

// The Browser application's installer copies its server, viewer and launcher
// out of $APP_PACKAGE_DIR, which Remote only provides when the application
// ships infra/payload.tar.gz. Without it the install fails at that line.
func TestBrowserApplicationInstallScriptStagesItsFiles(t *testing.T) {
	registry, err := NewRegistry(EmbeddedCatalog(), nil)
	if err != nil {
		t.Fatalf("load registry: %v", err)
	}
	script, ok := registry.Script("browser")
	if !ok {
		t.Fatal("browser application has no install script")
	}
	staging, _, found := strings.Cut(string(script), "\nbash -s <<'REMOTE_SCRIPT_")
	if !found || !strings.Contains(staging, "APP_PACKAGE_DIR=$(mktemp -d)") {
		t.Fatalf("install script does not stage an infra payload:\n%.300s", script)
	}

	probe := staging + "\nls \"$APP_PACKAGE_DIR/infra\"\n"
	output, err := exec.Command("bash", "-c", probe).CombinedOutput()
	if err != nil {
		t.Fatalf("run staging: %v\n%s", err, output)
	}
	staged := strings.Fields(string(output))
	for _, want := range []string{"app.js", "browser-up.sh", "cli.mjs", "index.html", "open-url.mjs", "server.mjs", "style.css"} {
		found := false
		for _, name := range staged {
			if name == want {
				found = true
			}
		}
		if !found {
			t.Errorf("staged files %v are missing %s", staged, want)
		}
	}
}
