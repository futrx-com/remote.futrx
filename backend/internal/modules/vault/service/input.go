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
	Value           string     `json:"value"`
	BaseURL         string     `json:"baseUrl"`
	Auth            vault.Auth `json:"auth"`
	Rules           []string   `json:"rules"`
	AddressVariable string     `json:"addressVariable"`
	OutsideRuns     bool       `json:"outsideRuns"`
}

// secret checks the input and returns the secret it describes under key.
func (in Input) secret(key string) (vault.Secret, error) {
	if !vault.ValidVariable(key) {
		return vault.Secret{}, vault.ErrInvalidKey
	}
	if vault.ReservedVariable(key) {
		return vault.Secret{}, vault.ErrReservedKey
	}
	variable := strings.TrimSpace(in.AddressVariable)
	if variable == "" {
		variable = key + vault.AddressSuffix
	}
	if !vault.ValidVariable(variable) || vault.ReservedVariable(variable) || variable == key {
		return vault.Secret{}, vault.ErrInvalidVariable
	}
	base, err := site(in.BaseURL)
	if err != nil {
		return vault.Secret{}, err
	}
	auth, err := checkedAuth(in.Auth)
	if err != nil {
		return vault.Secret{}, err
	}
	rules := []string{}
	for _, text := range in.Rules {
		if strings.TrimSpace(text) == "" {
			continue
		}
		rule, err := vault.ParseRule(text)
		if err != nil {
			return vault.Secret{}, err
		}
		rules = append(rules, rule.String())
	}
	if len(rules) == 0 {
		return vault.Secret{}, vault.ErrRulesRequired
	}
	if len(rules) > vault.MaxRules {
		return vault.Secret{}, vault.ErrTooManyRules
	}
	if in.Value != "" && !validValue(in.Value) {
		return vault.Secret{}, vault.ErrInvalidValue
	}
	return vault.Secret{
		Key: key, BaseURL: base, Auth: auth, Rules: rules, AddressVariable: variable, OutsideRuns: in.OutsideRuns,
	}, nil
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

// checkedAuth checks how the site expects the secret.
func checkedAuth(auth vault.Auth) (vault.Auth, error) {
	auth.Name = strings.TrimSpace(auth.Name)
	valid := false
	switch auth.Type {
	case vault.AuthAuto, vault.AuthBearer:
		auth.Name, valid = "", true
	case vault.AuthBasic:
		valid = auth.Name != "" && !strings.Contains(auth.Name, ":") && printable(auth.Name)
	case vault.AuthHeader:
		valid = auth.Name != "" && strings.Trim(strings.ToLower(auth.Name), "abcdefghijklmnopqrstuvwxyz0123456789-_") == "" &&
			!managedHeader(auth.Name)
	case vault.AuthQuery:
		valid = auth.Name != "" && printable(auth.Name)
	}
	if !valid || len(auth.Name) > vault.MaxKeyLength {
		return vault.Auth{}, vault.ErrInvalidAuth
	}
	return auth, nil
}

// managedHeader reports whether the gateway sets or removes this header, so
// a secret sent in it would not arrive.
func managedHeader(name string) bool {
	switch strings.ToLower(name) {
	case "host", "content-length", "content-type", "expect", "cookie":
		return true
	}
	for _, header := range connectionHeaders() {
		if strings.EqualFold(header, name) {
			return true
		}
	}
	return false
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
