package service

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// redactor replaces values with their placeholders wherever a site repeats
// them: as they are or in Base64, plain or escaped as JSON, URLs and HTML do.
// It is a safety net: a site that changes a value in another way can still
// reveal it.
//
// An agent can often make a site repeat a text of its choice. So neither what
// is held back nor how long the search takes may depend on how much of the
// value such a text gets right; only a complete match may show.
type redactor struct {
	forms   []redactedForms
	escapes []escape
	base    uint64
	// window is how much of an unfinished answer is held back: enough for any
	// form, rounded up.
	window int
}

// redactedForms are the ways to write the values that have the same length.
// Hashes find them in the same number of steps whatever the searched text is.
type redactedForms struct {
	size int
	// drop removes the oldest character from a rolling hash of this length.
	drop  uint64
	forms []redactedForm
}

// redactedForm is one way to write a value and its hash. before and after are
// how many characters next to it encode a part of the value as well.
type redactedForm struct {
	placeholder   string
	text          string
	hash          uint64
	before, after int
}

// escape reads one escaped character at the start of data and returns it with
// its length, or 0 when there is none. Escapes start with marker.
type escape struct {
	marker byte
	read   func(data []byte) (c byte, length int)
}

// span is a part of a text that a placeholder replaces.
type span struct {
	start, end  int
	placeholder string
}

// redactedBody removes the values from a body while it streams.
type redactedBody struct {
	redactor *redactor
	source   io.ReadCloser
	buffer   []byte // read from source, not yet decided on
	ready    []byte // safe to hand out
	err      error
}

// newRedactor returns the redactor for the values of secrets.
func newRedactor(secrets []revealedSecret) *redactor {
	r := &redactor{
		base:    rand.Uint64() | 1,
		escapes: []escape{{'\\', readBackslash}, {'%', readPercent}, {'&', readReference}},
	}
	if slices.ContainsFunc(secrets, func(secret revealedSecret) bool { return strings.Contains(secret.value, " ") }) {
		r.escapes = append(r.escapes, escape{'+', readQuery})
	}
	for _, secret := range secrets {
		r.add(secret)
	}
	return r
}

// add has the redactor replace the value of one more secret.
func (r *redactor) add(secret revealedSecret) {
	for _, form := range append(base64Forms(secret.value), redactedForm{text: secret.value}) {
		form.placeholder = secret.Placeholder()
		// A broken escape just before the value, as in %5 before "e...", takes
		// its first characters for its own. So they are not needed for a match,
		// as long as enough others are left to tell it from other text.
		ignored := min(vault.IgnoredPrefix, max(0, len(form.text)-vault.MinSearched))
		form.text, form.before = form.text[ignored:], form.before+ignored
		drop := uint64(1)
		for i := range len(form.text) {
			form.hash = form.hash*r.base + uint64(form.text[i])
			drop *= r.base
		}
		at := slices.IndexFunc(r.forms, func(f redactedForms) bool { return f.size == len(form.text) })
		if at < 0 {
			at = len(r.forms)
			r.forms = append(r.forms, redactedForms{size: len(form.text), drop: drop})
		}
		r.forms[at].forms = append(r.forms[at].forms, form)
		r.window = max(r.window, ((form.before+len(form.text)+form.after)*vault.MaxEscapeLength/1024+1)*1024)
	}
}

// base64Forms returns what the value looks like inside any text in Base64,
// such as a whole login header. It depends on where in a group of three the
// value starts. The characters that also encode what is around the value
// differ, so they are only counted.
func base64Forms(value string) []redactedForm {
	var forms []redactedForm
	for _, encoding := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		for before := range 3 {
			encoded := encoding.EncodeToString([]byte(strings.Repeat(" ", before) + value))
			start, end := (before*8+5)/6, (before+len(value))*8/6
			if end-start < vault.MinBase64Searched {
				continue
			}
			forms = append(forms, redactedForm{text: encoded[start:end], before: min(before, 1), after: len(encoded) - end})
		}
	}
	return forms
}

// text returns text without the values.
func (r *redactor) text(text string) string {
	clean, rest := r.clean([]byte(text))
	return string(append(clean, rest...))
}

// reader returns body without the values.
func (r *redactor) reader(body io.ReadCloser) io.ReadCloser {
	return &redactedBody{redactor: r, source: body}
}

// clean returns data up to the end of the last form in it, with each form
// replaced, and the rest of data, which holds none.
func (r *redactor) clean(data []byte) (clean, rest []byte) {
	found := r.find(nil, data, nil)
	for _, escape := range r.escapes {
		// Twice, for an escaped text inside another one.
		text, origins := data, []int(nil)
		for range 2 {
			if text, origins = unescape(text, origins, escape); text == nil {
				break
			}
			found = r.find(found, text, origins)
		}
	}
	slices.SortFunc(found, func(a, b span) int { return cmp.Or(a.start-b.start, b.end-a.end) })
	from := 0
	for _, match := range found {
		// Matches that overlap share one placeholder.
		if match.start >= from {
			clean = append(append(clean, data[from:match.start]...), match.placeholder...)
		}
		from = max(from, match.end)
	}
	return clean, data[from:]
}

// find appends to found where the forms are in text. origins gives the place
// of each character, and of the end, in the data that text was read from; nil
// means text is that data.
func (r *redactor) find(found []span, text []byte, origins []int) []span {
	for _, same := range r.forms {
		hash := uint64(0)
		for i, c := range text {
			hash = hash*r.base + uint64(c)
			start := i + 1 - same.size
			if start < 0 {
				continue
			}
			if start > 0 {
				hash -= uint64(text[start-1]) * same.drop
			}
			for _, form := range same.forms {
				if hash != form.hash || string(text[start:i+1]) != form.text {
					continue
				}
				match := span{max(0, start-form.before), min(len(text), i+1+form.after), form.placeholder}
				if origins != nil {
					match.start, match.end = origins[match.start], origins[match.end]
				}
				found = append(found, match)
				break
			}
		}
	}
	return found
}

// undecided returns how many bytes at the end of data to hold back because a
// form could still be arriving. It does not look at whether those bytes start
// one: a right guess would be held back and a wrong one arrive, and the value
// could be found one character at a time. A control character ends the wait,
// since no value contains one, so events and lines are passed on at once.
func (r *redactor) undecided(data []byte) int {
	size := 0
	for size < len(data) && size < r.window {
		if isControl(data[len(data)-1-size]) {
			break
		}
		size++
	}
	return size
}

// Read hands out what has arrived as soon as it is decided.
func (b *redactedBody) Read(p []byte) (int, error) {
	for len(b.ready) == 0 {
		if b.err != nil {
			return 0, b.err
		}
		chunk := make([]byte, 32<<10)
		n, err := b.source.Read(chunk)
		b.buffer, b.err = append(b.buffer, chunk[:n]...), err
		// Searching only once enough has gathered, or a line has ended, keeps
		// an answer that arrives byte by byte from being searched every time.
		if err != nil || len(b.buffer) >= 2*b.redactor.window || slices.ContainsFunc(chunk[:n], isControl) {
			b.release()
		}
	}
	n := copy(p, b.ready)
	b.ready = b.ready[n:]
	return n, nil
}

// Close closes the site's body.
func (b *redactedBody) Close() error { return b.source.Close() }

// release moves the decided part of the buffer to ready, without the values.
// An answer that breaks off ends before the undecided part: it may be cut in
// the middle of the value, which the search would not have found.
func (b *redactedBody) release() {
	clean, rest := b.redactor.clean(b.buffer)
	keep := 0
	if b.err != io.EOF {
		keep = b.redactor.undecided(rest)
	}
	split := len(rest) - keep
	b.ready = append(clean, rest[:split]...)
	b.buffer = append([]byte(nil), rest[split:]...)
}

// isControl reports whether c is a control character, which no value has.
func isControl(c byte) bool { return c < ' ' || c == 0x7f }

// unescape returns data with the characters escape can read in place of their
// escapes, and where each came from. from gives the same for data itself, or
// is nil. It returns nil when there is nothing to unescape.
func unescape(data []byte, from []int, escape escape) (text []byte, origins []int) {
	origin := func(at int) int {
		if from == nil {
			return at
		}
		return from[at]
	}
	changed := false
	if bytes.IndexByte(data, escape.marker) < 0 {
		return nil, nil
	}
	text, origins = make([]byte, 0, len(data)), make([]int, 0, len(data)+1)
	for at := 0; at < len(data); {
		c, length := data[at], 1
		if c == escape.marker || escape.marker == '+' {
			if read, size := escape.read(data[at:]); size > 0 {
				c, length, changed = read, size, true
			}
		}
		text, origins = append(text, c), append(origins, origin(at))
		at += length
	}
	if !changed {
		return nil, nil
	}
	return text, append(origins, origin(len(data)))
}

// readBackslash reads the escapes of JSON and JavaScript.
func readBackslash(data []byte) (byte, int) {
	if len(data) < 2 {
		return 0, 0
	}
	if c, ok := hexadecimal(data, `\u00`); ok {
		return c, 6
	}
	if c, ok := hexadecimal(data, `\x`); ok {
		return c, 4
	}
	return data[1], 2
}

// readPercent reads the escapes of URLs.
func readPercent(data []byte) (byte, int) {
	if c, ok := hexadecimal(data, "%"); ok {
		return c, 3
	}
	return 0, 0
}

// readQuery reads the escapes of URL queries, where + is a space.
func readQuery(data []byte) (byte, int) {
	if data[0] == '+' {
		return ' ', 1
	}
	return readPercent(data)
}

// readReference reads the character references of HTML.
func readReference(data []byte) (byte, int) {
	end := bytes.IndexByte(data[:min(len(data), vault.MaxEscapeLength)], ';')
	if end < 0 {
		return 0, 0
	}
	name := strings.ToLower(string(data[1:end]))
	switch name {
	case "amp":
		return '&', end + 1
	case "lt":
		return '<', end + 1
	case "gt":
		return '>', end + 1
	case "quot":
		return '"', end + 1
	case "apos":
		return '\'', end + 1
	}
	number, ok := strings.CutPrefix(name, "#")
	if !ok {
		return 0, 0
	}
	base := 10
	if digits, ok := strings.CutPrefix(number, "x"); ok {
		number, base = digits, 16
	}
	code, err := strconv.ParseUint(number, base, 8)
	if err != nil {
		return 0, 0
	}
	return byte(code), end + 1
}

// hexadecimal reads the two hexadecimal digits after prefix at the start of
// data.
func hexadecimal(data []byte, prefix string) (byte, bool) {
	if len(data) < len(prefix)+2 || string(data[:len(prefix)]) != prefix {
		return 0, false
	}
	code, err := strconv.ParseUint(string(data[len(prefix):len(prefix)+2]), 16, 8)
	return byte(code), err == nil
}
