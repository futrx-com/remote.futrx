package tests

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math/rand/v2"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

const placeholder = "protected-by-remote-send-requests-to-API_TOKEN_URL"

// answered returns what an agent receives when the site answers with response.
func answered(t *testing.T, response service.Response) (service.Response, error) {
	t.Helper()
	f := newFixture(t)
	f.save(t, "API_TOKEN", newSecret())
	f.site.answer = func(service.UpstreamRequest) (service.Response, error) { return response, nil }
	token := f.token(t)
	return f.send(token, "API_TOKEN", "GET", "/echo")
}

func TestTheValueIsRemovedFromAnswers(t *testing.T) {
	forms := map[string]string{
		"plain":                 secret,
		"query":                 url.QueryEscape(secret),
		"path":                  url.PathEscape(secret),
		"lower-case percent":    strings.ToLower(url.QueryEscape(secret)),
		"twice in a URL":        url.QueryEscape(url.QueryEscape(secret)),
		"PHP JSON":              strings.ReplaceAll(secret, "/", `\/`),
		"ASP.NET JSON":          strings.NewReplacer("+", `\u002B`, "/", `\u002f`).Replace(secret),
		"JavaScript":            strings.ReplaceAll(secret, "/", `\x2f`),
		"HTML":                  strings.NewReplacer("+", "&#43;", "/", "&#x2F;", "=", "&#0061;").Replace(secret),
		"base64":                base64.RawStdEncoding.EncodeToString([]byte(secret)),
		"base64 for URLs":       base64.RawURLEncoding.EncodeToString([]byte(secret)),
		"base64 in PHP JSON":    strings.ReplaceAll(base64.RawStdEncoding.EncodeToString([]byte(secret)), "/", `\/`),
		"JSON inside JSON":      strings.NewReplacer("/", `\\\/`, "+", `\\u002B`).Replace(secret),
		"HTML inside HTML":      strings.ReplaceAll(secret, "+", "&amp;#43;"),
		"every character in %x": fmt.Sprintf("%%%s", strings.Join(hexBytes(secret), "%")),
	}
	for name, form := range forms {
		body := "<" + form + form + "> s3cr3t/value+with=sign " + form
		want := "<" + placeholder + placeholder + "> s3cr3t/value+with=sign " + placeholder
		for reader, source := range map[string]io.Reader{
			"whole": strings.NewReader(body), "byte by byte": iotest.OneByteReader(strings.NewReader(body)),
			"halves": iotest.HalfReader(strings.NewReader(body)), "data with EOF": iotest.DataErrReader(strings.NewReader(body)),
		} {
			response, err := answered(t, service.Response{
				Status: 200, Header: textproto.MIMEHeader{"X-Echo": {"got " + form}, "Content-Length": {"99"}}, Body: io.NopCloser(source),
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := read(t, response); got != want {
				t.Errorf("%s, %s: body = %q, want %q", name, reader, got, want)
			}
			if got := response.Header.Get("X-Echo"); got != "got "+placeholder {
				t.Errorf("%s: header = %q", name, got)
			}
			if response.Header.Get("Content-Length") != "" {
				t.Error("the old length was kept")
			}
		}
	}
}

func hexBytes(text string) []string {
	var out []string
	for i := range len(text) {
		out = append(out, fmt.Sprintf("%02x", text[i]))
	}
	return out
}

// Characters that are escaped, and that escapes are made of.
func TestAwkwardValuesAreRemovedToo(t *testing.T) {
	const awkward = `a\\b"c&d%25e'f<g>&amp;h i`
	quoted, err := json.Marshal(awkward)
	if err != nil {
		t.Fatal(err)
	}
	for name, form := range map[string]string{
		"plain": awkward, "JSON": strings.Trim(string(quoted), `"`), "HTML": html.EscapeString(awkward),
		"query": url.QueryEscape(awkward), "path": url.PathEscape(awkward),
	} {
		f := newFixture(t)
		input := newSecret()
		input.Value = awkward
		f.save(t, "API_TOKEN", input)
		f.site.answer = func(service.UpstreamRequest) (service.Response, error) { return respond(200, "["+form+"]"), nil }
		token := f.token(t)
		response, err := f.send(token, "API_TOKEN", "GET", "/")
		if err != nil {
			t.Fatal(err)
		}
		// A character next to such a value may go with it.
		if got := read(t, response); got != "["+placeholder+"]" && got != placeholder+"]" {
			t.Errorf("%s: %q became %q", name, form, got)
		}
	}
}

// What is held back must not tell a right guess from a wrong one. Otherwise
// an agent that can make a site repeat a text finds the value one character
// at a time.
func TestHoldingBackDoesNotRevealPartsOfTheValue(t *testing.T) {
	firstPiece := func(text string) int {
		source, feed := io.Pipe()
		defer feed.Close()
		response, err := answered(t, service.Response{Status: 200, Header: textproto.MIMEHeader{}, Body: source})
		if err != nil {
			t.Fatal(err)
		}
		go func() { _, _ = io.WriteString(feed, text) }()
		buffer := make([]byte, 64<<10)
		n, err := response.Body.Read(buffer)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Without the last character, which the rest of the value decides.
	encoded := base64.RawStdEncoding.EncodeToString([]byte(secret))
	encodings := []string{secret, url.QueryEscape(secret), encoded[:len(encoded)-1]}
	for _, form := range encodings {
		for size := 1; size < len(form); size++ {
			wrong := form[:size-1] + "~"
			for _, before := range []string{"line\n", strings.Repeat("x", 20_000)} {
				if right, wrong := firstPiece(before+form[:size]), firstPiece(before+wrong); right != wrong {
					t.Fatalf("%d right characters arrive as %d bytes, a wrong one as %d", size, right, wrong)
				}
			}
		}
	}
}

func TestBasicCredentialsAreRemovedFromAnswers(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", newSecret())
	f.site.answer = func(r service.UpstreamRequest) (service.Response, error) {
		return respond(200, "you sent "+r.Header.Get("Authorization")), nil
	}
	token := f.token(t)
	response, err := f.send(token, "API_TOKEN", "GET", "/", func(r *service.Request) {
		r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("me:"+placeholder)))
	})
	// "me:" fills the first group of Base64 characters.
	if got := read(t, response); err != nil || strings.TrimRight(got, "=") != "you sent Basic bWU6"+placeholder {
		t.Fatalf("answer = %q, %v", got, err)
	}
}

// Base64 looks different depending on what precedes the value.
func TestTheValueIsFoundInsideOtherBase64(t *testing.T) {
	for _, before := range []string{"", "a", "ab", "abc", "Bearer ", "Authorization: Bearer "} {
		for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding} {
			encoded := encoding.EncodeToString([]byte(before + secret + " and more"))
			response, err := answered(t, respond(200, encoded))
			if err != nil {
				t.Fatal(err)
			}
			got := read(t, response)
			if !strings.Contains(got, placeholder) || len(got) > len(encoded)-len(secret)*8/6+3+len(placeholder) {
				t.Errorf("after %q: %q became %q", before, encoded, got)
			}
		}
	}
}

// What was held back may be a part of the value. An agent can break an answer
// off at a moment of its choice, for example by deleting the secret.
func TestAnAnswerThatBreaksOffKeepsWhatWasHeldBack(t *testing.T) {
	for size := 1; size < len(secret); size++ {
		response, err := answered(t, service.Response{Status: 200, Header: textproto.MIMEHeader{}, Body: io.NopCloser(
			io.MultiReader(strings.NewReader("first line\nAuthorization: Bearer "+secret[:size]), iotest.ErrReader(io.ErrUnexpectedEOF)))})
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(response.Body)
		if string(got) != "first line\n" || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("after %d characters: %q, %v", size, got, err)
		}
	}
}

// A broken escape before the value must not hide it.
func TestTextBeforeTheValueCannotHideIt(t *testing.T) {
	for _, value := range []string{secret, "edca/0123456789+x", "5edca/0123456789+", "0025ca/0123456789", "a/bcdefgh ijklmnop", "edca/0123456"} {
		f := newFixture(t)
		input := newSecret()
		input.Value = value
		f.save(t, "API_TOKEN", input)
		token := f.token(t)
		for _, before := range []string{"%", "%5", "%2", "%25", "%25%5", "%252", "%255", `\\`, `\\\\`, `\u00`, `\u002`, `\x`, `\x2`, "&", "&#", "&amp;#", "+"} {
			for _, form := range []string{value, url.QueryEscape(value), url.PathEscape(url.PathEscape(value)), strings.ReplaceAll(value, "/", `\/`),
				strings.ReplaceAll(value, "/", `\u002f`), strings.ReplaceAll(value, "+", "&#43;"), base64.StdEncoding.EncodeToString([]byte(value))} {
				f.site.answer = func(service.UpstreamRequest) (service.Response, error) { return respond(200, before+form), nil }
				response, err := f.send(token, "API_TOKEN", "GET", "/")
				if err != nil {
					t.Fatal(err)
				}
				if got := read(t, response); !strings.Contains(got, placeholder) || strings.Contains(got, form[len(form)/2:]) {
					t.Errorf("%q hides %q: %q", before, form, got)
				}
			}
		}
	}
}

// A short value is found where it stands, and not in what only ends like it.
func TestAShortValueIsNotTakenForOtherText(t *testing.T) {
	for _, tc := range []struct{ value, text, want string }{
		{"password", "a crossword, a sword and password", "a crossword, a sword and " + placeholder},
		{"password1", "my sword1 and password1", "my sword1 and " + placeholder},
		{"1234", "0123 2345 1234", "0123 2345 " + placeholder},
		{"a/b", `a%2Fb a\/b a&#x2F;b a-b`, placeholder + " " + placeholder + " " + placeholder + " a-b"},
		{"hunter2", "aHVudGVyMg hunter3", placeholder + " hunter3"},
	} {
		f := newFixture(t)
		input := newSecret()
		input.Value = tc.value
		f.save(t, "API_TOKEN", input)
		f.site.answer = func(service.UpstreamRequest) (service.Response, error) { return respond(200, tc.text), nil }
		response, err := f.send(f.token(t), "API_TOKEN", "GET", "/")
		if err != nil {
			t.Fatal(err)
		}
		if got := read(t, response); got != tc.want {
			t.Errorf("%s: %q became %q, want %q", tc.value, tc.text, got, tc.want)
		}
	}
}

// A value that is also a part of the gateway's address must not break it.
func TestAShortValueLeavesTheGatewayAddressWhole(t *testing.T) {
	for _, value := range []string{"vault", "project", "a", "v1", "example"} {
		f := newFixture(t)
		input := newSecret()
		input.Value = value
		f.save(t, "API_TOKEN", input)
		f.site.answer = func(service.UpstreamRequest) (service.Response, error) {
			return respond(302, "", "Location", "https://api.example.com/v1/9?x="+value, "Link", "<https://api.example.com/v1/9>"), nil
		}
		response, err := f.send(f.token(t), "API_TOKEN", "GET", "/")
		if err != nil {
			t.Fatal(err)
		}
		address := f.variables(t)["API_TOKEN_URL"]
		if got := response.Header.Get("Location"); got != address+"/9?x="+placeholder {
			t.Errorf("%s: Location = %q", value, got)
		}
		if got := response.Header.Get("Link"); got != "<"+address+"/9>" {
			t.Errorf("%s: Link = %q", value, got)
		}
	}
}

// Everything else must come through as it was sent, whatever the pieces.
func TestOtherAnswersAreUnchanged(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for _, alphabet := range []string{"", `\`, `\%&;#x25u0041`, "%252F", "&#x2F;\n", "a", secret} {
		for range 10 {
			text := randomBytes(random.IntN(60_000))
			for i := range text {
				if alphabet != "" {
					text[i] = alphabet[random.IntN(len(alphabet))]
				}
			}
			var pieces io.Reader = bytes.NewReader(text)
			if random.IntN(2) == 0 {
				pieces = iotest.HalfReader(pieces)
			}
			response, err := answered(t, service.Response{Status: 200, Header: textproto.MIMEHeader{}, Body: io.NopCloser(pieces)})
			if err != nil {
				t.Fatal(err)
			}
			if got := read(t, response); got != string(text) {
				t.Fatalf("a text of %d characters from %q was changed", len(text), alphabet)
			}
		}
	}
}

func TestAStreamedAnswerKeepsStreaming(t *testing.T) {
	source, feed := io.Pipe()
	response, err := answered(t, service.Response{Status: 200, Header: textproto.MIMEHeader{}, Body: source})
	if err != nil {
		t.Fatal(err)
	}
	received := make(chan string)
	go func() {
		buffer := make([]byte, 100)
		for {
			n, err := response.Body.Read(buffer)
			if err != nil {
				close(received)
				return
			}
			received <- string(buffer[:n])
		}
	}()
	for _, event := range []string{"data: one\n\n", "data: two\n\n"} {
		go func() { _, _ = io.WriteString(feed, event) }()
		select {
		case got := <-received:
			if got != event {
				t.Fatalf("got %q, want %q", got, event)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%q was held back", event)
		}
	}
	feed.CloseWithError(errors.New("connection lost"))
	if _, open := <-received; open {
		t.Fatal("data after the end")
	}
}

func TestAnswersCannotActOnRemotesAddress(t *testing.T) {
	response, err := answered(t, respond(302, "",
		"Location", "https://api.example.com/v1/new?x=1", "Link", `<https://api.example.com/v1/list?page=2>; rel="next"`,
		"Set-Cookie", "a=b", "Clear-Site-Data", `"*"`, "Strict-Transport-Security", "max-age=1", "Access-Control-Allow-Origin", "*",
		"Content-Security-Policy", "x", "X-Kept", "1", "Connection", "X-Hop", "X-Hop", "1"))
	if err != nil {
		t.Fatal(err)
	}
	header := response.Header
	if len(header) != 3 || header.Get("X-Kept") != "1" ||
		!strings.HasPrefix(header.Get("Location"), "https://remote.test/vault-gateway/") || !strings.HasSuffix(header.Get("Location"), "/API_TOKEN/new?x=1") ||
		!strings.Contains(header.Get("Link"), "/API_TOKEN/list?page=2>") {
		t.Fatalf("headers = %v", header)
	}
	elsewhere, err := answered(t, respond(302, "", "Location", "https://cdn.example.net/file"))
	if err != nil || elsewhere.Header.Get("Location") != "https://cdn.example.net/file" {
		t.Fatalf("other site = %v, %v", elsewhere.Header, err)
	}
	carried, err := answered(t, respond(302, "", "Location", "https://evil.example/?back=https://api.example.com/v1/me"))
	if err != nil || carried.Header.Get("Location") != "https://evil.example/?back=https://api.example.com/v1/me" {
		t.Fatalf("the gateway address left with a redirect: %v, %v", carried.Header, err)
	}
	relative, err := answered(t, respond(302, "", "Location", "/v1/new"))
	if err != nil || !strings.HasSuffix(relative.Header.Get("Location"), "/API_TOKEN/new") {
		t.Fatalf("relative = %v, %v", relative.Header, err)
	}
}

func TestAnswersThatCannotBeCheckedAreRefused(t *testing.T) {
	_, err := answered(t, respond(200, "\x1f\x8b", "Content-Encoding", "br"))
	wantError(t, "compressed answer", err, vault.ErrUncheckable)
	_, err = answered(t, respond(206, "half"))
	wantError(t, "partial answer", err, vault.ErrUncheckable)
	for _, status := range []int{0, 101, 199, 600} {
		body := &closeRecorder{Reader: strings.NewReader("")}
		_, err = answered(t, service.Response{Status: status, Header: textproto.MIMEHeader{}, Body: body})
		wantError(t, "status "+strconv.Itoa(status), err, vault.ErrUpstream)
		if !body.closed {
			t.Errorf("status %d: the connection was left open", status)
		}
	}
}

// closeRecorder remembers that it was closed.
type closeRecorder struct {
	io.Reader
	closed bool
}

func (c *closeRecorder) Close() error {
	c.closed = true
	return nil
}

func TestErrorsFromTheSiteAreCleaned(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", newSecret())
	f.site.answer = func(service.UpstreamRequest) (service.Response, error) {
		return service.Response{}, errors.New("bad header " + secret)
	}
	token := f.token(t)
	_, err := f.send(token, "API_TOKEN", "GET", "/")
	wantError(t, "failure", err, vault.ErrUpstream)
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("the error contains the value: %v", err)
	}
}
