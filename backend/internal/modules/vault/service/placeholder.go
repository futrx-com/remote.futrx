package service

import (
	"bytes"
	"encoding/base64"
	"html"
	"io"
	"net/url"
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// substitution puts a secret's value where an agent wrote its placeholder, and
// changes nothing else. The placeholder has only characters that no encoding
// of a URL, a form, JSON or XML changes, so it is found in all of them.
type substitution struct {
	placeholder string
	value       string
}

// filledBody puts the value in a request's body while the body is sent.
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

// escaped returns the substitution for a text where escape writes the value.
func (s substitution) escaped(escape func(string) string) substitution {
	return substitution{placeholder: s.placeholder, value: escape(s.value)}
}

// forBody returns the substitution for a body of contentType that begins with
// start, so the site reads the exact value from it.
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

// text returns text with the value in place, and whether it had the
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

// inHeaders reports whether one of a header's values has the placeholder.
func (s substitution) inHeaders(values []string) bool {
	return slices.ContainsFunc(values, func(value string) bool {
		_, found := s.header(value)
		return found
	})
}

// fill returns data with the value in place, and whether it had the
// placeholder. Unless data has ended, rest is the part at its end that depends
// on what follows. A longer name after the placeholder makes it the one of
// another secret.
func (s substitution) fill(data []byte, ended bool) (filled, rest []byte, found bool) {
	for {
		at := bytes.Index(data, []byte(s.placeholder))
		if at < 0 {
			break
		}
		after := at + len(s.placeholder)
		if after == len(data) && !ended {
			break
		}
		text := s.value
		if after < len(data) && vault.ValidVariable("_"+string(data[after:after+1])) {
			text = s.placeholder
		} else {
			found = true
		}
		filled = append(append(filled, data[:at]...), text...)
		data = data[after:]
	}
	split := len(data)
	if !ended {
		split -= s.unfinished(data)
	}
	return append(filled, data[:split]...), data[split:], found
}

// unfinished returns how many bytes at the end of data may be the start of a
// placeholder. The placeholder is no secret, so this may depend on them.
func (s substitution) unfinished(data []byte) int {
	for size := min(len(data), len(s.placeholder)); size > 0; size-- {
		if strings.HasPrefix(s.placeholder, string(data[len(data)-size:])) {
			return size
		}
	}
	return 0
}

// Read hands out what has arrived, with the value in place.
func (b *filledBody) Read(p []byte) (int, error) {
	for len(b.ready) == 0 {
		if b.err != nil {
			return 0, b.err
		}
		chunk := make([]byte, 32<<10)
		n, err := b.source.Read(chunk)
		filled, rest, found := b.fill(append(b.buffer, chunk[:n]...), err == io.EOF)
		if found && b.fixed {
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
