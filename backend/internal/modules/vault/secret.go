package vault

import (
	"net/url"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// Secret is a protected secret without its value: which site it is for, how
// that site expects it, and which requests agents may make with it. It is
// what the page shows and what the store keeps beside the encrypted value.
type Secret struct {
	Key string `json:"key"`
	// BaseURL is the site, such as https://api.example.com/v1. Gateway paths
	// and rules are relative to it.
	BaseURL string `json:"baseUrl"`
	Auth    Auth   `json:"auth"`
	// Rules list the allowed requests as ParseRule reads them.
	Rules []string `json:"rules"`
	// AddressVariable names the variable agents get the gateway address in.
	AddressVariable string `json:"addressVariable"`
	// OutsideRuns also lets the project's terminals, services and scripts use
	// the secret, at an address that keeps working when no agent runs.
	OutsideRuns bool   `json:"outsideRuns"`
	UpdatedAt   int64  `json:"updatedAt"`
	UpdatedBy   string `json:"updatedBy"`
}

// Auth is how a site expects the secret. Name is the username for AuthBasic,
// the header for AuthHeader, the URL parameter for AuthQuery, and unused for
// AuthAuto and AuthBearer.
type Auth struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
}

// ProjectID identifies the project that owns a secret.
type ProjectID = project.ID

// SameDestination reports whether both secrets send their value to the same
// site in the same way. A stored value may only be kept when they do:
// otherwise whoever edits a secret could redirect it to a site of their own.
func (s Secret) SameDestination(other Secret) bool {
	return s.BaseURL == other.BaseURL && s.Auth == other.Auth
}

// SharesVariable reports whether two secrets of one project would need the
// same environment variable for different things.
func (s Secret) SharesVariable(other Secret) bool {
	return s.AddressVariable == other.AddressVariable || s.AddressVariable == other.Key || s.Key == other.AddressVariable
}

// Placeholder is what agents see instead of the value.
func (s Secret) Placeholder() string {
	return PlaceholderPrefix + s.AddressVariable
}

// gitHost reports whether the site is a well-known Git host.
func (s Secret) gitHost() bool {
	base, err := url.Parse(s.BaseURL)
	if err != nil {
		return false
	}
	switch base.Host {
	case "github.com", "gitlab.com", "codeberg.org":
		return true
	}
	return false
}

// GitRemotes returns the prefixes of Git remotes this secret serves, such as
// https://github.com/ and git@github.com:, or nil when it is not for Git: no
// rule names Git, and it does not allow everything at a well-known Git host.
func (s Secret) GitRemotes() []string {
	git := false
	for _, text := range s.Rules {
		rule, err := ParseRule(text)
		git = git || err == nil && (rule.git() || rule.everything() && s.Auth.Type == AuthAuto && s.gitHost())
	}
	base, err := url.Parse(s.BaseURL)
	if !git || err != nil {
		return nil
	}
	path := strings.TrimPrefix(base.Path, "/")
	if path != "" {
		path += "/"
	}
	return []string{
		s.BaseURL + "/",
		"git@" + base.Hostname() + ":" + path,
		"ssh://git@" + base.Hostname() + "/" + path,
	}
}

// ValidVariable reports whether name can name an environment variable.
func ValidVariable(name string) bool {
	if name == "" || len(name) > MaxKeyLength {
		return false
	}
	for i, r := range name {
		letter := r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '_'
		if !letter && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// ReservedVariable reports whether name belongs to the shell, to Git's
// configuration variables, or to Remote, so a secret may not replace it.
func ReservedVariable(name string) bool {
	switch name {
	case "PATH", "HOME", "USER", "SHELL", "PWD", "TERM", "LANG":
		return true
	}
	return strings.HasPrefix(name, "REMOTE_") || strings.HasPrefix(name, "GIT_CONFIG_") || strings.HasPrefix(name, "LD_")
}
