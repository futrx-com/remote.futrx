// Package config reads the server's configuration from its environment, once,
// at startup. Features never read the environment; the wiring passes them
// these values through each feature's own configuration.
package config

import "os"

// Host is what the server's environment says about the host it runs on: the
// whole environment, which the processes it starts begin from, and the
// folders the agent CLIs keep their state in.
type Host struct {
	// Environ is the server's environment.
	Environ []string
	// Home is $HOME, the server user's home folder.
	Home string
	// ClaudeConfigDir is $CLAUDE_CONFIG_DIR, or empty when it is unset.
	ClaudeConfigDir string
	// CodexHome is $CODEX_HOME, or empty when it is unset.
	CodexHome string
	// KimiCodeHome is $KIMI_CODE_HOME, or empty when it is unset.
	KimiCodeHome string
}

// LoadHost reads Host from the server's environment.
func LoadHost() Host {
	return Host{
		Environ:         os.Environ(),
		Home:            os.Getenv("HOME"),
		ClaudeConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
		CodexHome:       os.Getenv("CODEX_HOME"),
		KimiCodeHome:    os.Getenv("KIMI_CODE_HOME"),
	}
}
