package tests

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// withBody gives a request a body of contentType, with its length unless
// chunked.
func withBody(contentType string, body io.Reader, length int) func(*service.Request) {
	return func(r *service.Request) {
		r.Body, r.ContentLength = io.NopCloser(body), int64(length)
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
	}
}

// posted returns the request and the body the site gets for body.
func posted(t *testing.T, value, contentType, body string, chunked bool) (service.UpstreamRequest, string) {
	t.Helper()
	f := newFixture(t)
	input := newSecret()
	input.Value = value
	f.save(t, "API_TOKEN", input)
	_, token, _ := f.grant(t, member)
	length := len(body)
	if chunked {
		length = -1
	}
	if _, err := f.send(token, "API_TOKEN", "POST", "/x", withBody(contentType, strings.NewReader(body), length)); err != nil {
		t.Fatal(err)
	}
	sent := f.site.last(t)
	got, err := io.ReadAll(sent.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !chunked && len(body) <= vault.BodySearchLimit && sent.ContentLength != int64(len(got)) {
		t.Errorf("the site was told %d bytes and got %d", sent.ContentLength, len(got))
	}
	return sent, string(got)
}

// The site must read exactly the value, and everything else must stay as the
// agent wrote it.
func TestTheValueGoesIntoTheBody(t *testing.T) {
	const awkward = `a"b\c&d<e>'f+g/h=i%j k`
	field := func(t *testing.T, body string) string {
		form, err := url.ParseQuery(body)
		if err != nil {
			t.Fatal(err)
		}
		return form.Get("key")
	}
	member := func(t *testing.T, body string) string {
		var object struct{ Key string }
		if err := json.Unmarshal([]byte(body), &object); err != nil {
			t.Fatalf("%v in %s", err, body)
		}
		return object.Key
	}
	element := func(t *testing.T, body string) string {
		var element struct {
			Key string `xml:"key"`
		}
		if err := xml.Unmarshal([]byte(body), &element); err != nil {
			t.Fatalf("%v in %s", err, body)
		}
		return element.Key
	}
	plain := func(_ *testing.T, body string) string {
		return strings.TrimSuffix(strings.TrimPrefix(body, "data: "), "\n")
	}
	for _, tc := range []struct {
		name, contentType, before, after string
		read                             func(*testing.T, string) string
		// known means the kind of body can be told only from its start.
		known bool
	}{
		{"text", "text/plain", "data: ", "\n", plain, false},
		{"no type", "", "data: ", "\n", plain, false},
		{"JSON", "application/json; charset=utf-8", `{"a": 1,  "key":"`, `","b":[ ]}`, member, false},
		{"a kind of JSON", "application/vnd.api+json", `{"key":"`, `"}`, member, false},
		{"form", "application/x-www-form-urlencoded", "a=x%20y&key=", "&b=+", field, false},
		{"JSON sent as a form", "application/x-www-form-urlencoded", ` {"key":"`, `"}`, member, true},
		{"JSON without a type", "", `{"key":"`, `"}`, member, true},
		{"XML", "text/xml", "<r><a> </a><key>", "</key></r>", element, false},
	} {
		for _, chunked := range []bool{false, true} {
			if chunked && tc.known {
				continue
			}
			t.Run(tc.name+" chunked="+strconv.FormatBool(chunked), func(t *testing.T) {
				sent, got := posted(t, awkward, tc.contentType, tc.before+placeholder+tc.after, chunked)
				if value := tc.read(t, got); value != awkward {
					t.Errorf("the site reads %q from %q", value, got)
				}
				if !strings.HasPrefix(got, tc.before) || !strings.HasSuffix(got, tc.after) {
					t.Errorf("the rest changed: %q", got)
				}
				if login := sent.Header.Get("Authorization"); login != "" {
					t.Errorf("a login was added: %q", login)
				}
			})
		}
	}
}

func TestTheValueGoesIntoAMultipartForm(t *testing.T) {
	file := randomBytes(20_000)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "a.bin")
	_, _ = part.Write(file)
	_ = form.WriteField("key", placeholder)
	_ = form.Close()
	_, got := posted(t, secret, form.FormDataContentType(), body.String(), false)
	read, err := multipart.NewReader(strings.NewReader(got), form.Boundary()).ReadForm(1 << 20)
	if err != nil || read.Value["key"][0] != secret || read.File["file"][0].Size != int64(len(file)) {
		t.Fatalf("the site reads %+v, %v", read, err)
	}
}

func TestABodyWithoutThePlaceholderIsUnchanged(t *testing.T) {
	for name, body := range map[string]string{
		"short": `{"key":"none"}`, "part of it": placeholder[:len(placeholder)-1], "another secret": placeholder + "2", "another secret first": placeholder + "_B " + placeholder[:9],
		"long": string(randomBytes(3 * vault.BodySearchLimit)), "exactly the limit": strings.Repeat("p", vault.BodySearchLimit),
	} {
		sent, got := posted(t, secret, "application/octet-stream", body, false)
		if got != body || sent.ContentLength != int64(len(body)) {
			t.Errorf("%s: %d bytes became %d, announced as %d", name, len(body), len(got), sent.ContentLength)
		}
		if sent.Header.Get("Authorization") != "Bearer "+secret {
			t.Errorf("%s: no login", name)
		}
	}
}

// However the body arrives, and wherever in it the placeholder is.
func TestTheValueIsPutIntoABodyInPieces(t *testing.T) {
	body := placeholder + " " + placeholder + "2 " + placeholder + placeholder + "." + strings.Repeat("protected-by-", 9_000) + placeholder
	want := secret + " " + placeholder + "2 " + placeholder + secret + "." + strings.Repeat("protected-by-", 9_000) + secret
	for name, pieces := range map[string]io.Reader{
		"whole": strings.NewReader(body), "halves": iotest.HalfReader(strings.NewReader(body)),
		"byte by byte": iotest.OneByteReader(strings.NewReader(body)), "data with EOF": iotest.DataErrReader(strings.NewReader(body)),
	} {
		f := newFixture(t)
		f.save(t, "API_TOKEN", newSecret())
		_, token, _ := f.grant(t, member)
		if _, err := f.send(token, "API_TOKEN", "POST", "/x", withBody("text/plain", pieces, -1)); err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(f.site.last(t).Body); err != nil || string(got) != want {
			t.Errorf("%s: got %d bytes, %v; want %d", name, len(got), err, len(want))
		}
	}
}

func TestABodyThatBreaksOffIsNotSentAsWhole(t *testing.T) {
	broken := func() io.Reader {
		return io.MultiReader(strings.NewReader("start"), iotest.ErrReader(io.ErrUnexpectedEOF))
	}
	f := newFixture(t)
	f.save(t, "API_TOKEN", newSecret())
	_, token, _ := f.grant(t, member)
	_, err := f.send(token, "API_TOKEN", "POST", "/x", withBody("text/plain", broken(), 100))
	wantError(t, "short", err, vault.ErrInvalidRequest)
	if len(f.site.requests) != 0 {
		t.Fatal("the site got a part of the body")
	}
	if _, err := f.send(token, "API_TOKEN", "POST", "/x", withBody("text/plain", broken(), -1)); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(f.site.last(t).Body); string(got) != "start" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("in chunks: %q, %v", got, err)
	}
}

// A pack has checksums and lengths of its own.
func TestWhatGitSendsIsUnchanged(t *testing.T) {
	f := newFixture(t)
	f.save(t, "GIT_TOKEN", secretFor("https://git.example.com"))
	_, token, _ := f.grant(t, member)
	body := "PACK " + strings.Replace(placeholder, "API", "GIT", 1)
	for _, length := range []int{len(body), -1} {
		if _, err := f.send(token, "GIT_TOKEN", "POST", "/o/r.git/git-receive-pack", withBody("application/x-git-receive-pack-request", strings.NewReader(body), length)); err != nil {
			t.Fatal(err)
		}
		sent := f.site.last(t)
		if got, _ := io.ReadAll(sent.Body); string(got) != body || !strings.HasPrefix(sent.Header.Get("Authorization"), "Basic ") {
			t.Errorf("the site got %q with %v", got, sent.Header)
		}
	}
}

// An echoing site gets the value and the agent gets the placeholder back.
func TestBodiesOverHTTP(t *testing.T) {
	for _, protocol := range []string{"HTTP/1.1", "HTTP/2.0"} {
		t.Run(protocol, func(t *testing.T) { testBodiesOver(t, protocol) })
	}
}

func testBodiesOver(t *testing.T, protocol string) {
	type arrival struct {
		length int64
		login  string
		body   string
		err    error
	}
	arrivals := make(chan arrival, 1)
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Proto != protocol {
			t.Errorf("the request came over %s", r.Proto)
		}
		body, err := io.ReadAll(r.Body)
		arrivals <- arrival{r.ContentLength, r.Header.Get("Authorization"), string(body), err}
		_, _ = w.Write(body)
	}, func(far *httptest.Server) { far.EnableHTTP2 = protocol == "HTTP/2.0" })
	input := newSecret()
	input.BaseURL = "https://example.com/hook"
	s.save(t, "API_TOKEN", input)
	address := s.variables(t)["API_TOKEN_URL"]
	filler := strings.Repeat("x", 2*vault.BodySearchLimit)

	for _, tc := range []struct {
		name, body, want, login string
		length                  int64
	}{
		{"webhook", "data: " + placeholder, "data: " + secret, "", int64(len("data: " + secret))},
		{"before a large file", placeholder + "\n" + filler + "\n" + placeholder, secret + "\n" + filler + "\n" + secret, "", -1},
		{"large file", filler, filler, "Bearer " + secret, int64(len(filler))},
	} {
		response, answer := call(t, "POST", address, tc.body, "Content-Type", "text/plain")
		got := <-arrivals
		if got.err != nil || got.body != tc.want || got.length != tc.length || got.login != tc.login {
			t.Errorf("%s: the site got %d bytes announced as %d, login %q, %v", tc.name, len(got.body), got.length, got.login, got.err)
		}
		if response.StatusCode != 200 || answer != tc.body {
			t.Errorf("%s: the agent got %d and %d bytes, want its own %d", tc.name, response.StatusCode, len(answer), len(tc.body))
		}
	}

	response, answer := call(t, "POST", address, filler+"\n"+placeholder, "Content-Type", "text/plain")
	if got := <-arrivals; got.err == nil || strings.Contains(got.body, placeholder) || strings.Contains(got.body, secret) {
		t.Errorf("after a large file: the site got %d bytes, %v", len(got.body), got.err)
	}
	if response.StatusCode != http.StatusBadRequest || !strings.Contains(answer, "first 256 KB") {
		t.Errorf("after a large file: the agent got %d %.200s", response.StatusCode, answer)
	}
	// The site got a part of it, so it counts as a use.
	if last := s.audit.entries[len(s.audit.entries)-1]; last.Action != coreaudit.ActionProjectProtectedSecretUse || last.OK {
		t.Errorf("recorded %+v", last)
	}
}

// Someone who types into a request must reach the site while it is open.
func TestABodyInPiecesIsNotHeldBack(t *testing.T) {
	pieces := make(chan string)
	s := newServer(t, func(_ http.ResponseWriter, r *http.Request) {
		buffer := make([]byte, 1000)
		for {
			n, err := r.Body.Read(buffer)
			if n > 0 {
				pieces <- string(buffer[:n])
			}
			if err != nil {
				return
			}
		}
	})
	s.save(t, "API_TOKEN", secretFor("https://example.com"))
	body, feed := io.Pipe()
	request, err := http.NewRequest("POST", s.variables(t)["API_TOKEN_URL"]+"/live", body)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		if response, err := http.DefaultClient.Do(request); err == nil {
			_ = response.Body.Close()
		}
	}()
	for _, tc := range []struct{ typed, want string }{{"hello", "hello"}, {placeholder + "\n", secret + "\n"}, {"bye\n", "bye\n"}} {
		_, _ = io.WriteString(feed, tc.typed)
		select {
		case got := <-pieces:
			if got != tc.want {
				t.Errorf("%q arrived as %q", tc.typed, got)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%q was held back", tc.typed)
		}
	}
	_ = feed.Close()
}
