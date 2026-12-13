package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// kimiLoginOutput is what `kimi login` 2.10.0 prints, with Remote's
// global-region variables set, before the user enters the code, as captured
// from a real run with the code replaced.
const kimiLoginOutput = "\nOpening browser for Kimi device login: https://www.kimi.ai/code/authorize_device?user_code=T906-Q0QV\n" +
	"If the browser did not open, paste the URL above and enter code: T906-Q0QV\n" +
	"Code expires in 1800s.\nWaiting for authorization to complete…\n"

// kimiLoginLauncher is runnerDeviceLauncher for the kimi command.
type kimiLoginLauncher struct {
	*runnerDeviceLauncher
}

// Installed reports whether command is kimi.
func (kimiLoginLauncher) Installed(command string) bool { return command == "kimi" }

// kimiSignIn builds Kimi for a server whose home is home with a login that
// prints kimiLoginOutput and, once approved, exits with finish's error,
// and returns its sign-in binding and the launcher.
func kimiSignIn(t *testing.T, home string, finish func() error) (auth.Binding, kimiLoginLauncher) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("KIMI_CODE_HOME", "")
	launcher := kimiLoginLauncher{&runnerDeviceLauncher{output: kimiLoginOutput, approve: make(chan struct{}), finish: finish}}
	binding, ok := kimiNewRuntime(t, module.BuildDependencies{AccountAuthorizer: &kimiRunAccountAuthorizer{}, Launcher: launcher}).AuthBinding(service.ProviderKimi)
	if !ok {
		t.Fatal("Kimi has no sign-in binding")
	}
	return binding, launcher
}

// Kimi signs in with `kimi login` on the host: Remote shows the link and
// code it prints until the code expires, and the host counts as signed in
// once a file is in the Kimi Code credentials folder. The status keeps the
// shape Kimi's routes always sent.
func TestKimiDeviceSignIn(t *testing.T) {
	home := t.TempDir()
	binding, launcher := kimiSignIn(t, home, func() error {
		folder := filepath.Join(home, ".kimi-code", "credentials")
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(folder, "kimi-code.json"), []byte(`{"refresh_token":"r"}`), 0o600)
	})
	if binding.Flow() != auth.FlowDevice || binding.Authenticated() {
		t.Fatalf("flow %q, signed in %v", binding.Flow(), binding.Authenticated())
	}
	if raw, err := json.Marshal(binding.Status()); err != nil || string(raw) != `{"authenticated":false,"deviceLogin":{"active":false}}` {
		t.Fatalf("status = %s, %v", raw, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	before := time.Now()
	state, err := binding.StartDevice(ctx)
	if err != nil || state.VerificationURI != "https://www.kimi.ai/code/authorize_device?user_code=T906-Q0QV" || state.UserCode != "T906-Q0QV" {
		t.Fatalf("StartDevice() = %+v, %v", state, err)
	}
	if expires := time.Unix(state.ExpiresAt, 0); expires.Before(before.Add(29*time.Minute-time.Second)) || expires.After(before.Add(29*time.Minute+2*time.Second)) {
		t.Fatalf("code expires at %v, want 29 minutes after %v", expires, before)
	}
	command := launcher.command(t)
	if command.Name != "kimi" || !slices.Equal(command.Args, []string{"login"}) ||
		!slices.Contains(command.Env([]string{"PATH=/bin"}), "KIMI_CODE_HOME="+filepath.Join(home, ".kimi-code")) ||
		!slices.Contains(command.Env([]string{"PATH=/bin"}), "KIMI_CODE_OAUTH_HOST=https://auth.kimi.ai") ||
		!slices.Contains(command.Env([]string{"PATH=/bin", "KIMI_CODE_BASE_URL=https://api.kimi.com/coding/v1"}), "KIMI_CODE_BASE_URL=https://api.kimi.ai/coding/v1") {
		t.Fatalf("login command = %s %q", command.Name, command.Args)
	}
	close(launcher.approve)
	snapshot := runnerWaitForLogin(t, binding)
	if !snapshot.Login.Completed || !snapshot.Authenticated {
		t.Fatalf("snapshot after approval = %+v", snapshot)
	}
	if status, ok := binding.Status().(runner.DeviceStatus); !ok || !status.Authenticated || !status.DeviceLogin.Completed {
		t.Fatalf("status after approval = %#v", binding.Status())
	}
}

// A login that fails or ends without saving a login says so, as Kimi's
// sign-in always did, and a server without kimi says it is not installed.
func TestKimiDeviceSignInFailures(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, tc := range []struct {
		finish func() error
		want   string
	}{
		{func() error { return errors.New("exit status 1") }, "kimi login failed: exit status 1"},
		{func() error { return nil }, "Kimi login ended before authentication completed."},
	} {
		binding, launcher := kimiSignIn(t, t.TempDir(), tc.finish)
		if _, err := binding.StartDevice(ctx); err != nil {
			t.Fatal(err)
		}
		close(launcher.approve)
		if snapshot := runnerWaitForLogin(t, binding); snapshot.Login.Error != tc.want {
			t.Errorf("login error = %q, want %q", snapshot.Login.Error, tc.want)
		}
	}
	t.Setenv("HOME", t.TempDir())
	binding, ok := kimiNewRuntime(t, module.BuildDependencies{}).AuthBinding(service.ProviderKimi)
	if !ok {
		t.Fatal("Kimi has no sign-in binding")
	}
	if _, err := binding.StartDevice(ctx); !errors.Is(err, runner.ErrCLINotInstalled) {
		t.Fatalf("StartDevice(no launcher) = %v", err)
	}
}
