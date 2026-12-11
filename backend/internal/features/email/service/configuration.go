package service

import (
	"net"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/email"
)

// SMTPConfiguration is the complete, secret-bearing SMTP account the server
// sends through. It is write-only above the store and sender: nothing above
// the service ever reads Password back out for display.
type SMTPConfiguration struct {
	Host           string
	Port           uint16
	TLSMode        TLSMode
	Authentication AuthenticationMode
	Username       string
	Password       string
	FromAddress    string
}

// PublicSMTPConfiguration is what the admin-facing API and its callers are
// allowed to know about a stored configuration: everything except the
// password, represented only by PasswordConfigured.
type PublicSMTPConfiguration struct {
	Host               string
	Port               uint16
	TLSMode            TLSMode
	Authentication     AuthenticationMode
	Username           string
	FromAddress        string
	PasswordConfigured bool
}

// SMTPSettings is the settings-read result. A nil Configuration is the valid
// unconfigured state.
type SMTPSettings struct {
	Configuration *PublicSMTPConfiguration
}

// ConfigureRequest is the service's input for Configure: the public fields
// exactly as the API layer decoded and mapped them, plus a password with
// three-state semantics - nil means omitted (retain the stored secret),
// a pointer to "" means explicitly cleared (invalid whenever authentication
// is enabled).
type ConfigureRequest struct {
	Host           string
	Port           uint16
	TLSMode        TLSMode
	Authentication AuthenticationMode
	Username       string
	Password       *string
	FromAddress    string
}

// TLSMode selects how the SMTP integration secures the connection: starttls,
// implicit, or none.
type TLSMode string

// AuthenticationMode selects how the SMTP integration authenticates: plain,
// login, or none.
type AuthenticationMode string

// dnsLabelPattern matches one label of a DNS name.
var dnsLabelPattern = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

// Public projects cfg into its secret-free representation. A nil cfg (no
// configuration stored) projects to a nil *PublicSMTPConfiguration.
func Public(cfg *SMTPConfiguration) *PublicSMTPConfiguration {
	if cfg == nil {
		return nil
	}
	return &PublicSMTPConfiguration{
		Host:               cfg.Host,
		Port:               cfg.Port,
		TLSMode:            cfg.TLSMode,
		Authentication:     cfg.Authentication,
		Username:           cfg.Username,
		FromAddress:        cfg.FromAddress,
		PasswordConfigured: cfg.Password != "",
	}
}

// buildCandidate validates req and produces the complete configuration to
// verify and persist. current is the presently stored configuration (nil
// when none), consulted only to resolve an omitted password.
func buildCandidate(current *SMTPConfiguration, req ConfigureRequest) (SMTPConfiguration, error) {
	host, err := validateHost(req.Host)
	if err != nil {
		return SMTPConfiguration{}, err
	}
	if err := validatePort(req.Port); err != nil {
		return SMTPConfiguration{}, err
	}
	if !req.TLSMode.valid() || !req.Authentication.valid() {
		return SMTPConfiguration{}, email.ErrInvalidConfiguration
	}
	if req.TLSMode == email.TLSModeNone && req.Authentication != email.AuthenticationNone {
		// Never allow credentials to be configured for a plaintext transport.
		return SMTPConfiguration{}, email.ErrInvalidConfiguration
	}
	fromAddress, err := NormalizeAddress(req.FromAddress)
	if err != nil {
		return SMTPConfiguration{}, email.ErrInvalidConfiguration
	}

	candidate := SMTPConfiguration{
		Host:        host,
		Port:        req.Port,
		TLSMode:     req.TLSMode,
		FromAddress: fromAddress,
	}

	if req.Authentication == email.AuthenticationNone {
		candidate.Authentication = email.AuthenticationNone
		return candidate, nil
	}

	username := strings.TrimSpace(req.Username)
	if username == "" {
		return SMTPConfiguration{}, email.ErrInvalidConfiguration
	}

	var password string
	switch {
	case req.Password == nil:
		if current == nil || current.Password == "" {
			return SMTPConfiguration{}, email.ErrInvalidConfiguration
		}
		password = current.Password
	case *req.Password == "":
		return SMTPConfiguration{}, email.ErrInvalidConfiguration
	default:
		password = *req.Password
	}

	candidate.Authentication = req.Authentication
	candidate.Username = username
	candidate.Password = password
	return candidate, nil
}

// validateHost trims raw and requires a bare hostname: no scheme, path,
// query, whitespace, or embedded port. Only a valid DNS name, IPv4 address,
// or IPv6 literal (bracketed or bare) is accepted.
func validateHost(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	if host == "" {
		return "", email.ErrInvalidConfiguration
	}
	if strings.ContainsAny(host, " \t\r\n") || strings.Contains(host, "://") || strings.ContainsAny(host, "/?#@") {
		return "", email.ErrInvalidConfiguration
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		inner := host[1 : len(host)-1]
		if ip := net.ParseIP(inner); ip == nil || ip.To4() != nil {
			return "", email.ErrInvalidConfiguration
		}
		return inner, nil
	}
	if strings.Contains(host, ":") {
		// A bare IPv6 literal is the only legitimate reason for a colon here;
		// anything else is an embedded port.
		if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
			return host, nil
		}
		return "", email.ErrInvalidConfiguration
	}
	if net.ParseIP(host) != nil {
		return host, nil
	}
	if !validDNSName(host) {
		return "", email.ErrInvalidConfiguration
	}
	return host, nil
}

// validatePort rejects port 0, the only invalid uint16 port.
func validatePort(port uint16) error {
	if port == 0 {
		return email.ErrInvalidConfiguration
	}
	return nil
}

// validDNSName reports whether host is a DNS name of valid labels.
func validDNSName(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !dnsLabelPattern.MatchString(label) {
			return false
		}
	}
	return true
}

// valid reports whether the mode is one the SMTP integration supports.
func (m TLSMode) valid() bool {
	switch m {
	case email.TLSModeSTARTTLS, email.TLSModeImplicit, email.TLSModeNone:
		return true
	default:
		return false
	}
}

// valid reports whether the mode is one the SMTP integration supports.
func (m AuthenticationMode) valid() bool {
	switch m {
	case email.AuthenticationPlain, email.AuthenticationLogin, email.AuthenticationNone:
		return true
	default:
		return false
	}
}
