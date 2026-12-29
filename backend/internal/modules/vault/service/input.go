package service

import (
	"net/url"
	"path"
	"strings"
	"unicode"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// Input is what a project member saves for one protected secret. An empty
// Value keeps the stored one.
type Input struct {
	Value       string `json:"value"`
	BaseURL     string `json:"baseUrl"`
	OutsideRuns bool   `json:"outsideRuns"`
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
	base, err := site(in.BaseURL)
	if err != nil {
		return vault.Secret{}, err
	}
	if in.Value != "" && !validValue(in.Value) {
		return vault.Secret{}, vault.ErrInvalidValue
	}
	return vault.Secret{Key: key, BaseURL: base, OutsideRuns: in.OutsideRuns}, nil
}

// site returns the address in its one normal form, so two spellings of the
// same site compare equal and gateway paths can be appended to it.
func site(text string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(text))
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil ||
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
	host := strings.TrimSuffix(strings.ToLower(parsed.Host), ":443")
	return (&url.URL{Scheme: "https", Host: host, Path: trimmed}).String(), nil
}

// validValue reports whether value can be sent in a header and found in a
// response.
func validValue(value string) bool {
	return len(value) >= vault.MinValueLength && len(value) <= vault.MaxValueLength &&
		strings.TrimSpace(value) == value && printable(value)
}

// printable reports whether text is ASCII without control characters.
func printable(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r > '~' })
}
