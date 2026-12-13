package tests

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/process"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// claudeFakeLoginOutput is a fake `claude auth login` that records its
// environment in $FAKE_CLAUDE_LOGIN_ENV, prints the file
// $FAKE_CLAUDE_LOGIN_OUTPUT verbatim, and then, after a pause that ends the
// terminal read, prompts for the code. The pasted code becomes the refresh
// token of the host login it saves.
const claudeFakeLoginOutput = `
if [ "$1 $2" = "auth login" ]; then
  env > "$FAKE_CLAUDE_LOGIN_ENV"
  cat "$FAKE_CLAUDE_LOGIN_OUTPUT"
  sleep 0.2
  printf '\nPaste code here if prompted > '
  read code
  printf '{"claudeAiOauth":{"refreshToken":"%s"}}' "$code" > "$CLAUDE_CONFIG_DIR/.credentials.json"
  exit 0
fi
exit 2
`

func TestClaudeAuthURLStopsAtTerminalControls(t *testing.T) {
	const url = "https://claude.com/cai/oauth/authorize?code=true&client_id=abc&state=xyz"
	tests := map[string]string{
		"osc 8 hyperlink":  "If the browser didn't open, visit: \x1b]8;;" + url + "\x07" + url + "\x1b]8;;\x07\n",
		"osc 8 terminator": "visit: " + url + "\x1b]8;;\x07\n",
		"plain url":        "visit: " + url + "\n",
		// The URL ends one read of the terminal; the rest of the output
		// arrives in a later one.
		"url at end of read": "visit: " + url,
	}
	for name, output := range tests {
		t.Run(name, func(t *testing.T) {
			_, got, _ := claudeStartLogin(t, output)
			if got != url {
				t.Fatalf("matched %q, want %q", got, url)
			}
			if strings.ContainsAny(got, "\x1b\x07") {
				t.Fatalf("match contains terminal control bytes: %q", got)
			}
		})
	}
}

func TestClaudeCodeAuthEnvRequestsFullSignInLink(t *testing.T) {
	t.Setenv("CLAUDE_CODE_FULL_SIGN_IN_LINK", "0")
	_, _, env := claudeStartLogin(t, "visit: https://claude.com/cai/oauth/authorize?code=true\n")
	if path := "PATH=" + os.Getenv("PATH"); !slices.Contains(env, path) {
		t.Fatalf("env dropped PATH: %v", env)
	}
	count := 0
	for _, value := range env {
		if strings.HasPrefix(value, "CLAUDE_CODE_FULL_SIGN_IN_LINK=") {
			count++
			if value != "CLAUDE_CODE_FULL_SIGN_IN_LINK=1" {
				t.Fatalf("env has %q, want CLAUDE_CODE_FULL_SIGN_IN_LINK=1", value)
			}
		}
	}
	if count != 1 {
		t.Fatalf("CLAUDE_CODE_FULL_SIGN_IN_LINK set %d times in %v", count, env)
	}
}

// A sign-in without saved accounts completes once the pasted code has made
// the CLI save a usable host login.
func TestClaudePlainSignInCompletesWithThePastedCode(t *testing.T) {
	binding, _, _ := claudeStartLogin(t, "visit: https://claude.com/cai/oauth/authorize?code=true\n")
	if binding.Authenticated() {
		t.Fatal("signed in before the code was pasted")
	}
	if err := binding.SubmitCode(context.Background(), "pasted-code"); err != nil {
		t.Fatal(err)
	}
	if status := binding.Status().(auth.CodeStatus); !status.Authenticated || !status.Login.Completed || status.Login.Error != "" {
		t.Fatalf("status = %#v", status)
	}
}

// claudeStartLogin starts a plain (not saved-account) Claude sign-in whose CLI
// prints output, and returns the binding running it, the sign-in URL it
// found, and the environment the CLI ran with. The sign-in is cancelled when
// the test ends.
func claudeStartLogin(t *testing.T, output string) (auth.Binding, string, []string) {
	t.Helper()
	claudeInstallFakeClaude(t, claudeFakeLoginOutput)
	dir := t.TempDir()
	outputPath, envPath := filepath.Join(dir, "output"), filepath.Join(dir, "env")
	if err := os.WriteFile(outputPath, []byte(output), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_CLAUDE_LOGIN_OUTPUT", outputPath)
	t.Setenv("FAKE_CLAUDE_LOGIN_ENV", envPath)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	binding, ok := claudeNewTestRuntime(module.BuildDependencies{Launcher: process.New(os.Environ)}).AuthBinding(service.ProviderClaude)
	if !ok || binding.Flow() != auth.FlowCode {
		t.Fatalf("Claude's sign-in = %v, %q", ok, binding.Flow())
	}
	result, err := binding.StartCode(context.Background())
	t.Cleanup(func() { _ = binding.CancelCode(context.Background()) })
	if err != nil {
		t.Fatalf("start sign-in: %v", err)
	}
	if state := binding.Status().(auth.CodeStatus).Login; !state.Active || !state.AwaitingCode || state.AuthURL != result.URL {
		t.Fatalf("login state = %#v, want awaiting a code at %q", state, result.URL)
	}
	return binding, result.URL, strings.Split(strings.TrimSpace(claudeReadFile(t, envPath)), "\n")
}
