package antigravity

import (
	"os"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// testHost reads the host environment the way internal/config does at startup,
// so t.Setenv in a test reaches the code under test.
func testHost() service.HostEnvironment {
	return service.HostEnvironment{
		Home:            os.Getenv("HOME"),
		ClaudeConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
		CodexHome:       os.Getenv("CODEX_HOME"),
		KimiCodeHome:    os.Getenv("KIMI_CODE_HOME"),
		Environ:         os.Environ,
	}
}
