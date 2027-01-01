package service

import (
	"net/mail"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/crypto/ssh"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// Input is what a project member saves for one protected secret. An empty
// Value keeps the stored one.
type Input struct {
	Protocol string `json:"protocol,omitempty"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Username string `json:"username,omitempty"`
	Database string `json:"database,omitempty"`
	HostKey  string `json:"hostKey,omitempty"`
	AppID    string `json:"appId,omitempty"`
	SMTPPort int    `json:"smtpPort,omitempty"`

	Value   string `json:"value"`
	BaseURL string `json:"baseUrl"`
}

// secret checks the input and returns the secret it describes under key,
// without its address variable.
func (in Input) secret(key string) (vault.Secret, error) {
	usual := key + vault.AddressSuffix
	if !vault.ValidVariable(key) || !vault.ValidVariable(usual) {
		return vault.Secret{}, vault.ErrInvalidKey
	}
	if vault.ReservedVariable(key) || vault.ReservedVariable(usual) {
		return vault.Secret{}, vault.ErrReservedKey
	}
	if in.Protocol != "" && in.Protocol != "http" {
		return in.login(key)
	}
	if in.Host != "" || in.Port != 0 || in.Username != "" || in.Database != "" || in.HostKey != "" || in.AppID != "" || in.SMTPPort != 0 {
		return vault.Secret{}, vault.ErrInvalidLogin
	}
	base, err := site(in.BaseURL)
	if err != nil {
		return vault.Secret{}, err
	}
	if in.Value != "" && !validValue(in.Value) {
		return vault.Secret{}, vault.ErrInvalidValue
	}
	return vault.Secret{Key: key, BaseURL: base}, nil
}

// site returns the address in its one normal form, so two spellings of the
// same site compare equal and gateway paths can be appended to it.
func site(text string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(text))
	if err != nil || parsed.Scheme != "https" && parsed.Scheme != "http" || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.Opaque != "" {
		return "", vault.ErrInvalidSite
	}
	trimmed := strings.TrimSuffix(parsed.Path, "/")
	if parsed.RawPath != "" || trimmed != "" && path.Clean(trimmed) != trimmed || strings.ContainsAny(trimmed, "\\;") {
		return "", vault.ErrInvalidSite
	}
	for _, r := range parsed.Host + trimmed {
		if r > unicode.MaxASCII || unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", vault.ErrInvalidSite
		}
	}
	usual := ":443"
	if parsed.Scheme == "http" {
		usual = ":80"
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Host), usual)
	return (&url.URL{Scheme: parsed.Scheme, Host: host, Path: trimmed}).String(), nil
}

// validValue reports whether value can be sent in a header and found in a
// response.
func validValue(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && printable(value)
}

// printable reports whether text is ASCII without control characters.
func printable(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r > '~' })
}

var serverName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,251}[a-zA-Z0-9]$`)
var appName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
var loginName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_@.+-]{0,254}$`)

// login admits only the destination fields used by the selected protocol.
func (in Input) login(key string) (vault.Secret, error) {
	s := vault.Secret{Key: key, Protocol: in.Protocol, Host: strings.ToLower(strings.TrimSpace(in.Host)), Port: in.Port,
		Username: in.Username, Database: in.Database, HostKey: strings.TrimSpace(in.HostKey), AppID: in.AppID, SMTPPort: in.SMTPPort}
	bad := vault.ErrInvalidLogin
	if in.BaseURL != "" || !serverName.MatchString(s.Host) || s.Port < 1 || s.Port > 65535 ||
		!loginName.MatchString(s.Username) || strings.ContainsRune(in.Value, 0) ||
		s.Protocol != "ssh" && (s.HostKey != "" || strings.ContainsAny(in.Value, "\r\n")) ||
		!s.Mail() && s.AppID != "" || s.Protocol != "email" && s.SMTPPort != 0 ||
		s.Protocol != "mysql" && s.Protocol != "postgresql" && s.Database != "" {
		return vault.Secret{}, bad
	}
	switch s.Protocol {
	case "ssh":
		_, _, opts, rest, err := ssh.ParseAuthorizedKey([]byte(s.HostKey))
		if err != nil || len(opts) != 0 || len(rest) != 0 || strings.ContainsAny(s.HostKey, "\r\n") {
			return vault.Secret{}, vault.ErrHostKey
		}
		if in.Value != "" {
			if _, err := ssh.ParsePrivateKey([]byte(in.Value)); err != nil {
				return vault.Secret{}, vault.ErrPrivateKey
			}
		}
	case "postgresql", "mysql":
		if !loginName.MatchString(s.Database) {
			return vault.Secret{}, bad
		}
	case "smtp", "imap", "email":
		address, err := mail.ParseAddress(s.Username)
		if !appName.MatchString(s.AppID) || err != nil || address.Address != s.Username ||
			s.Protocol == "email" && (s.SMTPPort < 1 || s.SMTPPort > 65535 || s.SMTPPort == s.Port) {
			return vault.Secret{}, bad
		}
	default:
		return vault.Secret{}, bad
	}
	return s, nil
}
