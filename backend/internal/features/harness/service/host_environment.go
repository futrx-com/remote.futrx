package service

// HostEnvironment is what the harness CLIs need from the server's environment.
// The wiring reads it once at startup; the feature reads no environment
// variables itself.
type HostEnvironment struct {
	// Home is $HOME, the server user's home folder.
	Home string
	// ClaudeConfigDir is $CLAUDE_CONFIG_DIR, or empty when it is unset.
	ClaudeConfigDir string
	// CodexHome is $CODEX_HOME, or empty when it is unset.
	CodexHome string
	// KimiCodeHome is $KIMI_CODE_HOME, or empty when it is unset.
	KimiCodeHome string
	// Environ returns a copy of the server's environment, which the CLIs this
	// host runs start from. Tests may pass os.Environ.
	Environ func() []string
}

// Variables returns a copy of the server's environment, or nil when none was
// given.
func (h HostEnvironment) Variables() []string {
	if h.Environ == nil {
		return nil
	}
	return h.Environ()
}
