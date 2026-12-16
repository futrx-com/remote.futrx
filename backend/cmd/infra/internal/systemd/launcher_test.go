package systemd

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLauncherMatchesShellRendering(t *testing.T) {
	want := "#!/bin/bash\n" +
		"export BASE_URL=https://remote.example.com\n" +
		"export DATA_DIR=/opt/remote.futrx/data\n" +
		"export INSTALL_DIR=/opt/remote.futrx\n" +
		"exec /opt/remote.futrx/backend/remote \"$@\"\n"
	if got := string(Launcher("remote.example.com", "/opt/remote.futrx")); got != want {
		t.Errorf("launcher =\n%s\nwant\n%s", got, want)
	}
}

// TestLauncherRunsBackend installs the launcher for an ordinary and a hostile
// install path and runs it through PATH from another directory, as the former
// remote-cli-test.sh did.
func TestLauncherRunsBackend(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	elsewhere := filepath.Join(root, "elsewhere")
	for _, dir := range []string{binDir, elsewhere} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cliPath := filepath.Join(binDir, "remote")

	for _, tc := range []struct{ name, hostname string }{
		{"normal", "remote.example.com"},
		{"custom path '$(exit 99)", "updated.example.com"},
	} {
		installDir := filepath.Join(root, tc.name)
		backend := filepath.Join(installDir, "backend", "remote")
		if err := os.MkdirAll(filepath.Dir(backend), 0o755); err != nil {
			t.Fatal(err)
		}
		script := "#!/bin/bash\nprintf '%s\\0' \"$BASE_URL\" \"$DATA_DIR\" \"$INSTALL_DIR\" \"$@\"\nprintf 'backend stderr\\n' >&2\nexit 23\n"
		if err := os.WriteFile(backend, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		// Reinstall over the previous launcher with different settings.
		if err := os.WriteFile(cliPath, Launcher(tc.hostname, installDir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command("bash", "-n", cliPath).Run(); err != nil {
			t.Fatalf("%s: launcher is not valid bash: %v", tc.name, err)
		}

		cmd := exec.Command("bash", "-c", `remote "$@"`, "launcher", "setup-token", "argument with spaces", "$(exit 99)")
		cmd.Dir = elsewhere
		cmd.Env = append(os.Environ(), "PATH="+binDir+":"+os.Getenv("PATH"),
			"BASE_URL=wrong", "DATA_DIR=wrong", "INSTALL_DIR=wrong")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 23 {
			t.Fatalf("%s: backend exit status was not forwarded: %v", tc.name, err)
		}
		want := strings.Join([]string{"https://" + tc.hostname, installDir + "/data", installDir,
			"setup-token", "argument with spaces", "$(exit 99)"}, "\x00") + "\x00"
		if stdout.String() != want {
			t.Errorf("%s: arguments = %q, want %q", tc.name, stdout.String(), want)
		}
		if stderr.String() != "backend stderr\n" {
			t.Errorf("%s: stderr = %q", tc.name, stderr.String())
		}
	}
}
