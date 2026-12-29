package vault

import (
	"net/url"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// Secret is a protected secret without its value. It is what the page shows
// and what the store keeps beside the encrypted value.
type Secret struct {
	Key string `json:"key"`
	// BaseURL is the site, such as https://api.example.com/v1. Agents may make
	// every request below it, and gateway paths are relative to it.
	BaseURL string `json:"baseUrl"`
	// AddressVariable names the variable agents get the gateway address in.
	AddressVariable string `json:"addressVariable"`
	// OutsideRuns also lets the project's terminals, services and scripts use
	// the secret, at an address that keeps working when no agent runs.
	OutsideRuns bool   `json:"outsideRuns"`
	UpdatedAt   int64  `json:"updatedAt"`
	UpdatedBy   string `json:"updatedBy"`
}

// ProjectID identifies the project that owns a secret.
type ProjectID = project.ID

// SameDestination reports whether both secrets send their value to the same
// site. A stored value may only be kept when they do: otherwise whoever edits
// a secret could redirect it to a site of their own.
func (s Secret) SameDestination(other Secret) bool { return s.BaseURL == other.BaseURL }

// SharesVariable reports whether two secrets of one project would need the
// same environment variable for different things.
func (s Secret) SharesVariable(other Secret) bool {
	return s.AddressVariable == other.AddressVariable || s.AddressVariable == other.Key || s.Key == other.AddressVariable
}

// Placeholder is what agents see instead of the value.
func (s Secret) Placeholder() string {
	return PlaceholderPrefix + s.AddressVariable
}

// GitRemotes returns the prefixes of the Git remotes at the site, such as
// https://github.com/ and git@github.com:. An address for an API has none.
func (s Secret) GitRemotes() []string {
	base, err := url.Parse(s.BaseURL)
	if err != nil || strings.HasPrefix(base.Host, "api.") {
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
