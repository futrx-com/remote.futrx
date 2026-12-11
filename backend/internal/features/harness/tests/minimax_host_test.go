package tests

import (
	"os"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// minimaxTestHost reads the host environment the way internal/config does at
// startup, so t.Setenv in a test reaches the code under test.
func minimaxTestHost() service.HostEnvironment {
	return service.HostEnvironment{
		Home:            os.Getenv("HOME"),
		ClaudeConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
		CodexHome:       os.Getenv("CODEX_HOME"),
		KimiCodeHome:    os.Getenv("KIMI_CODE_HOME"),
		Environ:         os.Environ,
	}
}
