package config_test

import (
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/core/config"
)

func TestLoadHostReadsTheEnvironment(t *testing.T) {
	t.Setenv("HOME", "/home/person")
	t.Setenv("CLAUDE_CONFIG_DIR", "/claude")
	t.Setenv("CODEX_HOME", "/codex")
	t.Setenv("KIMI_CODE_HOME", "")
	host := config.LoadHost()
	if host.Home != "/home/person" || host.ClaudeConfigDir != "/claude" || host.CodexHome != "/codex" || host.KimiCodeHome != "" {
		t.Fatalf("host = %+v", host)
	}
	if !slices.Contains(host.Environ, "CODEX_HOME=/codex") {
		t.Fatal("Environ misses a variable that is set")
	}
}
