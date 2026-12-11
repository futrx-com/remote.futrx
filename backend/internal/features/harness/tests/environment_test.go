package tests

import (
	"os"
	"slices"
	"testing"
)

// harnessLoginVariables returns the variables that point a harness CLI, or
// the code that runs it, at a login or a home: the CLIs' homes and API
// keys. Tests start without them.
func harnessLoginVariables() []string {
	return []string{
		"CLAUDE_CONFIG_DIR", "CLAUDE_SECURESTORAGE_CONFIG_DIR", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN",
		"CODEX_HOME", "OPENAI_API_KEY", "KIMI_CODE_HOME", "MINIMAX_API_KEY", "GEMINI_API_KEY",
	}
}

// TestMain runs the harness tests in an environment of their own: HOME is a
// scratch folder, and none of harnessLoginVariables is set, so no test can
// read or change a login on the machine running it, such as a developer's
// own Claude Code login. A test binary a test starts as a fake CLI, with its
// arguments after "--", keeps the environment the code under test gave it.
func TestMain(m *testing.M) {
	if slices.Contains(os.Args, "--") {
		m.Run()
		return
	}
	home, err := os.MkdirTemp("", "harness-tests-home-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(home)
	if err := os.Setenv("HOME", home); err != nil {
		panic(err)
	}
	for _, name := range harnessLoginVariables() {
		if err := os.Unsetenv(name); err != nil {
			panic(err)
		}
	}
	m.Run()
}
