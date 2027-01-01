package vault

import (
	"net/url"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// Secret is a protected secret without its value. It is what the page shows
// and what the store keeps beside the encrypted value.
type Secret struct {
	Protocol string `json:"protocol,omitempty"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Username string `json:"username,omitempty"`
	Database string `json:"database,omitempty"`
	HostKey  string `json:"hostKey,omitempty"`
	AppID    string `json:"appId,omitempty"`
	SMTPPort int    `json:"smtpPort,omitempty"`
	Revision string `json:"revision,omitempty"`
	Key      string `json:"key"`
	// BaseURL is the site, such as https://api.example.com/v1. Agents may make
	// every request below it, and gateway paths are relative to it. With
	// http:// the value travels unencrypted.
	BaseURL string `json:"baseUrl"`
	// AddressVariable names the variable with the gateway address.
	AddressVariable string `json:"addressVariable"`
	UpdatedAt       int64  `json:"updatedAt"`
	UpdatedBy       string `json:"updatedBy"`
}

// ProjectID identifies the project that owns a secret.
type ProjectID = project.ID

// SameDestination reports whether both secrets send their value to the same
// site. A stored value may only be kept when they do: otherwise whoever edits
// a secret could redirect it to a site of their own.
func (s Secret) SameDestination(other Secret) bool {
	return s.Protocol == other.Protocol && s.BaseURL == other.BaseURL && s.Host == other.Host &&
		s.Port == other.Port && s.Username == other.Username && s.Database == other.Database &&
		s.HostKey == other.HostKey && s.AppID == other.AppID && s.SMTPPort == other.SMTPPort &&
		(!s.Mail() || s.UpdatedBy == other.UpdatedBy)
}

// Mail reports whether only an authorized app can use this login.
func (s Secret) Mail() bool {
	return s.Protocol == "email" || s.Protocol == "smtp" || s.Protocol == "imap"
}

// Stream identifies protocols served through the project-only stream endpoint.
func (s Secret) Stream() bool {
	return s.Protocol == "ssh" || s.Protocol == "mysql" || s.Protocol == "postgresql"
}

// Covers reports whether a request to address, without its query, may carry
// the value: it goes to the site or below it.
func (s Secret) Covers(address string) bool {
	return s.Protocol == "" && (address == s.BaseURL || strings.HasPrefix(address, s.BaseURL+"/"))
}

// SharesHost reports whether both sites are on one host. What one of them was
// sent may then come back from the other.
func (s Secret) SharesHost(other Secret) bool {
	if s.Protocol != "" || other.Protocol != "" {
		return false
	}
	own, err := url.Parse(s.BaseURL)
	if err != nil {
		return false
	}
	others, err := url.Parse(other.BaseURL)
	return err == nil && own.Hostname() == others.Hostname()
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

// ReservedVariable reports whether the shell or Remote owns the name.
func ReservedVariable(name string) bool {
	switch name {
	case "PATH", "HOME", "USER", "SHELL", "PWD", "TERM", "LANG":
		return true
	}
	return strings.HasPrefix(name, "REMOTE_") || strings.HasPrefix(name, "LD_")
}
