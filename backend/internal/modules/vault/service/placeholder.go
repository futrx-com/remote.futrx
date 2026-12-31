package service

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// substitution puts the values of a project's secrets where an agent wrote
// their placeholders, and changes nothing else. A placeholder has only
// characters that no encoding of a URL, a form, JSON or XML changes, so it is
// found in all of them.
type substitution struct {
	// standIns are what the placeholders stand for, by the variable that each
	// one names.
	standIns map[string]standIn
	// escape writes a value the way the text around it needs, or is nil.
	escape func(string) string
	used   *usedSecrets
}

// standIn is the value one placeholder stands for, or why the request may not
// have it.
type standIn struct {
	key     string
	value   string
	refused error
}

// usedSecrets are the secrets whose placeholders were found in a request. The
// site can answer while its body is still being sent.
type usedSecrets struct {
	mu   sync.Mutex
	keys []string
	// revoked are the secrets that changed since the request arrived.
	revoked []string
	refused error
}

// filledBody puts the values in a request's body while the body is sent.
type filledBody struct {
	substitution
	source io.ReadCloser
	buffer []byte // read from source, not yet decided on
	ready  []byte // to be sent
	err    error
	// fixed means the site was told the length of the body as the agent wrote
	// it, so nothing in it can be replaced any more.
	fixed bool
}

// wholeBody is a body that has been read already. Closing it closes the one
// it was read from.
type wholeBody struct {
	io.Reader
	io.Closer
}

// add remembers that a request has the placeholder of a secret.
func (u *usedSecrets) add(found standIn) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if found.refused == nil && slices.Contains(u.revoked, found.key) {
		found.refused = fmt.Errorf("%s: %w", found.key, vault.ErrChanged)
	}
	if u.refused == nil {
		u.refused = found.refused
	}
	if found.refused == nil && !slices.Contains(u.keys, found.key) {
		u.keys = append(u.keys, found.key)
	}
}

// revoke refuses a secret from now on, and reports whether the request already
// has its value.
func (u *usedSecrets) revoke(key string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.revoked = append(u.revoked, key)
	return slices.Contains(u.keys, key)
}

// refusal returns why a request may not have one of its placeholders, or nil.
func (u *usedSecrets) refusal() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.refused
}

// with returns key, followed by the other secrets the request uses.
func (u *usedSecrets) with(key string) []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	keys := []string{key}
	for _, used := range u.keys {
		if used != key {
			keys = append(keys, used)
		}
	}
	slices.Sort(keys[1:])
	return keys
}

// escaped returns the substitution for a text where escape writes the values.
func (s substitution) escaped(escape func(string) string) substitution {
	s.escape = escape
	return s
}

// forBody returns the substitution for a body of contentType that begins with
// start, so the site reads the exact values from it.
func (s substitution) forBody(contentType string, start []byte) substitution {
	kind, _, _ := strings.Cut(strings.ToLower(contentType), ";")
	kind = strings.TrimSpace(kind)
	form := kind == "application/x-www-form-urlencoded"
	// curl calls every body a form unless told otherwise, and many sites read
	// JSON from it all the same.
	start = bytes.TrimSpace(start)
	looksLikeJSON := bytes.HasPrefix(start, []byte("{")) || bytes.HasPrefix(start, []byte("["))
	switch {
	case strings.Contains(kind, "json"), looksLikeJSON && (form || kind == ""):
		return s.escaped(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace)
	case form:
		return s.escaped(url.QueryEscape)
	case strings.HasSuffix(kind, "xml"):
		return s.escaped(html.EscapeString)
	}
	return s
}

// text returns text with the values in place, and whether it had a
// placeholder.
func (s substitution) text(text string) (string, bool) {
	filled, _, found := s.fill([]byte(text), true)
	return string(filled), found
}

// header does the same for a header, also inside a Basic login.
func (s substitution) header(text string) (string, bool) {
	scheme, login, _ := strings.Cut(strings.TrimSpace(text), " ")
	if strings.EqualFold(scheme, "Basic") {
		if pair, err := base64.StdEncoding.DecodeString(strings.TrimSpace(login)); err == nil {
			if filled, found := s.text(string(pair)); found {
				return scheme + " " + base64.StdEncoding.EncodeToString([]byte(filled)), true
			}
		}
	}
	return s.text(text)
}

// inHeaders reports whether one of a header's values has a placeholder.
func (s substitution) inHeaders(values []string) bool {
	return slices.ContainsFunc(values, func(value string) bool {
		_, found := s.header(value)
		return found
	})
}

// fill returns data with the values in place, and whether it had a
// placeholder. Unless data has ended, rest is the part at its end that depends
// on what follows. The placeholder of a secret that does not exist, or that
// the request may not have, stays.
func (s substitution) fill(data []byte, ended bool) (filled, rest []byte, found bool) {
	for {
		at := bytes.Index(data, []byte(vault.PlaceholderPrefix))
		if at < 0 {
			break
		}
		start := at + len(vault.PlaceholderPrefix)
		end := start + variableLength(data[start:])
		if end == len(data) && end-start <= vault.MaxKeyLength && !ended {
			return append(filled, data[:at]...), data[at:], found
		}
		stands, known := s.standIns[string(data[start:end])]
		if !known || stands.refused != nil {
			filled, data = append(filled, data[:start]...), data[start:]
		} else {
			value := stands.value
			if s.escape != nil {
				value = s.escape(value)
			}
			filled, data = append(append(filled, data[:at]...), value...), data[end:]
		}
		if known {
			found = true
			s.used.add(stands)
		}
	}
	split := len(data)
	if !ended {
		split -= unfinishedPrefix(data)
	}
	return append(filled, data[:split]...), data[split:], found
}

// variableLength returns how many bytes at the start of data can be the name
// of a variable. It stops looking when they are too many for one.
func variableLength(data []byte) int {
	length := 0
	for length < len(data) && length <= vault.MaxKeyLength && vault.ValidVariable("_"+string(data[length])) {
		length++
	}
	return length
}

// unfinishedPrefix returns how many bytes at the end of data may be the start
// of a placeholder. Placeholders are no secret, so this may depend on them.
func unfinishedPrefix(data []byte) int {
	for size := min(len(data), len(vault.PlaceholderPrefix)); size > 0; size-- {
		if strings.HasPrefix(vault.PlaceholderPrefix, string(data[len(data)-size:])) {
			return size
		}
	}
	return 0
}

// Read hands out what has arrived, with the values in place.
func (b *filledBody) Read(p []byte) (int, error) {
	for len(b.ready) == 0 {
		if b.err != nil {
			return 0, b.err
		}
		chunk := make([]byte, 32<<10)
		n, err := b.source.Read(chunk)
		filled, rest, found := b.fill(append(b.buffer, chunk[:n]...), err == io.EOF)
		if refused := b.used.refusal(); refused != nil {
			filled, err = nil, refused
		} else if found && b.fixed {
			filled, err = nil, vault.ErrLatePlaceholder
		}
		b.ready, b.buffer, b.err = filled, rest, err
	}
	n := copy(p, b.ready)
	b.ready = b.ready[n:]
	return n, nil
}

// Close closes the agent's body.
func (b *filledBody) Close() error { return b.source.Close() }
