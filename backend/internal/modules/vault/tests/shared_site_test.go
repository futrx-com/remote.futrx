package tests

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/iotest"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

const (
	email               = `me+"test"@example.com`
	password            = "pa55 word&more"
	emailPlaceholder    = "protected-by-remote-send-requests-to-SHOP_EMAIL_URL"
	passwordPlaceholder = "protected-by-remote-send-requests-to-SHOP_PASSWORD_URL"
)

// newShop has an email and a password for one site, and other secrets for
// other ones.
func newShop(t *testing.T) (f *fixture, token string) {
	t.Helper()
	f = newFixture(t)
	for key, input := range map[string]service.Input{
		"SHOP_EMAIL":    {Value: email, BaseURL: "https://shop.example.com"},
		"SHOP_PASSWORD": {Value: password, BaseURL: "https://shop.example.com"},
		"SHOP_ADMIN":    {Value: "admin-value", BaseURL: "https://shop.example.com/admin"},
		"SHOP_PLAIN":    {Value: "unencrypted-site", BaseURL: "http://shop.example.com"},
		"ELSEWHERE":     {Value: "elsewhere-value", BaseURL: "https://elsewhere.example.com"},
	} {
		f.save(t, key, input)
	}
	return f, f.token(t)
}

// A login often needs two secrets at once. Each must arrive, whichever address
// the request was sent to.
func TestARequestCanUseEverySecretOfItsSite(t *testing.T) {
	const (
		both = `{"email":"` + emailPlaceholder + `","password":"` + passwordPlaceholder + `"}`
		pair = "e=" + emailPlaceholder + "&p=" + passwordPlaceholder
	)
	filled := `{"email":"me+\"test\"@example.com","password":"` + password + `"}`
	filledPair := "e=" + url.QueryEscape(email) + "&p=" + url.QueryEscape(password)
	long := strings.Repeat("x", 2*vault.BodySearchLimit)
	encoded := func(login string) string { return "Basic " + base64.StdEncoding.EncodeToString([]byte(login)) }
	body := func(contentType, text string, length int) func(*service.Request) {
		return func(r *service.Request) { withBody(contentType, iotest.HalfReader(strings.NewReader(text)), length)(r) }
	}
	for name, tc := range map[string]struct {
		change func(*service.Request)
		// header is where the site finds want, or empty for the body.
		header, want string
	}{
		"JSON":           {body("application/json", both, len(both)), "", filled},
		"JSON in chunks": {body("application/json", both, -1), "", filled},
		"a long body":    {body("application/json", both+long+both, len(both+long+both)), "", filled + long + filled},
		"a form":         {body("application/x-www-form-urlencoded", pair, len(pair)), "", filledPair},
		"a header":       {func(r *service.Request) { r.Header.Set("X-Login", emailPlaceholder+" "+passwordPlaceholder) }, "X-Login", email + " " + password},
		"a Basic login": {
			func(r *service.Request) {
				r.Header.Set("Authorization", encoded(emailPlaceholder+":"+passwordPlaceholder))
			},
			"Authorization", encoded(email + ":" + password),
		},
		"the address": {func(r *service.Request) { r.RawQuery = pair }, "query", filledPair},
	} {
		for _, key := range []string{"SHOP_EMAIL", "SHOP_PASSWORD"} {
			f, token := newShop(t)
			if _, err := f.send(token, key, "POST", "/api/login", tc.change); err != nil {
				t.Fatalf("%s through %s: %v", name, key, err)
			}
			sent := f.site.last(t)
			text, err := io.ReadAll(sent.Body)
			if err != nil {
				t.Fatal(err)
			}
			if sent.ContentLength > 0 && sent.ContentLength != int64(len(text)) {
				t.Errorf("%s through %s: announced %d bytes, sent %d", name, key, sent.ContentLength, len(text))
			}
			got := string(text)
			switch tc.header {
			case "":
			case "query":
				got = sent.URL.RawQuery
			default:
				got = sent.Header.Get(tc.header)
			}
			if got != tc.want {
				t.Errorf("%s through %s: the site got %.200q, want %.200q", name, key, got, tc.want)
			}
			if login := sent.Header.Get("Authorization"); login != "" && tc.header != "Authorization" {
				t.Errorf("%s through %s: a login was added: %q", name, key, login)
			}
		}
	}
}

func TestOnlyTheOtherSecretOfASiteIsUsed(t *testing.T) {
	f, token := newShop(t)
	if _, err := f.send(token, "SHOP_EMAIL", "GET", "/me", func(r *service.Request) {
		r.Header.Set("X-Password", passwordPlaceholder)
	}); err != nil {
		t.Fatal(err)
	}
	if sent := f.site.last(t); sent.Header.Get("X-Password") != password || sent.Header.Get("Authorization") != "" {
		t.Fatalf("the site got %v", sent.Header)
	}
}

// A site takes a placeholder for the value and may even answer with success.
// So the agent is told, and what to do instead.
func TestAPlaceholderForAnotherSiteIsRefused(t *testing.T) {
	for _, tc := range []struct{ key, path, other, site string }{
		{"SHOP_EMAIL", "/api", "ELSEWHERE", "https://elsewhere.example.com"},
		{"SHOP_EMAIL", "/api", "SHOP_PLAIN", "http://shop.example.com"},
		{"SHOP_PLAIN", "/api", "SHOP_EMAIL", "https://shop.example.com"},
		{"SHOP_EMAIL", "/api", "SHOP_ADMIN", "https://shop.example.com/admin"},
		{"SHOP_EMAIL", "/administrator", "SHOP_ADMIN", "https://shop.example.com/admin"},
		{"SHOP_EMAIL", "", "SHOP_ADMIN", "https://shop.example.com/admin"},
	} {
		placed := vault.PlaceholderPrefix + tc.other + "_URL"
		long := " " + strings.Repeat("x", 2*vault.BodySearchLimit)
		for name, change := range map[string]func(*service.Request){
			"body":   withBody("text/plain", strings.NewReader(placed), len(placed)),
			"header": func(r *service.Request) { r.Header.Set("X-Key", placed) },
			"query":  func(r *service.Request) { r.RawQuery = "key=" + placed },
			"path":   func(r *service.Request) { r.Path += "/" + placed },
			"beside its own": func(r *service.Request) {
				r.Header.Set("X-Key", placed)
				r.Header.Set("X-Own", vault.PlaceholderPrefix+tc.key+"_URL")
			},
			"start of a long body": withBody("text/plain", strings.NewReader(placed+long), len(placed+long)),
		} {
			f, token := newShop(t)
			_, err := f.send(token, tc.key, "POST", tc.path, change)
			wantError(t, tc.other+" in the "+name+" of a request with "+tc.key, err, vault.ErrOtherSite)
			if err != nil && (!strings.Contains(err.Error(), tc.site+";") || !strings.Contains(err.Error(), "$"+tc.other+"_URL") || strings.Contains(err.Error(), "-value") || strings.Contains(err.Error(), "unencrypted-site")) {
				t.Errorf("the agent is told %q", err)
			}
			if len(f.site.requests) != 0 || f.audit.count(coreaudit.ActionProjectProtectedSecretRefuse) != 1 {
				t.Errorf("%s: the site got %d requests, %d refusals recorded", name, len(f.site.requests), f.audit.count(coreaudit.ActionProjectProtectedSecretRefuse))
			}
		}
	}
	f, token := newShop(t)
	if _, err := f.send(token, "SHOP_EMAIL", "GET", "/admin/users", func(r *service.Request) {
		r.Header.Set("X-Key", vault.PlaceholderPrefix+"SHOP_ADMIN_URL")
	}); err != nil || f.site.last(t).Header.Get("X-Key") != "admin-value" {
		t.Errorf("below the other secret's site: %v", err)
	}
}

// Only while the body is sent does it turn out that it has a placeholder that
// may not go there.
func TestALatePlaceholderForAnotherSiteEndsTheRequest(t *testing.T) {
	placed := strings.Repeat("x", 2*vault.BodySearchLimit) + vault.PlaceholderPrefix + "ELSEWHERE_URL"
	for name, length := range map[string]int{"known length": len(placed), "chunks": -1} {
		f, token := newShop(t)
		f.site.answer = func(sent service.UpstreamRequest) (service.Response, error) {
			body, err := io.ReadAll(sent.Body)
			if strings.Contains(string(body), "ELSEWHERE") {
				t.Errorf("%s: the site got the placeholder", name)
			}
			return service.Response{}, err
		}
		_, err := f.send(token, "SHOP_EMAIL", "POST", "/upload", withBody("text/plain", strings.NewReader(placed), length))
		wantError(t, name, err, vault.ErrOtherSite)
		if uses := f.audit.count(coreaudit.ActionProjectProtectedSecretUse); uses != 1 {
			t.Errorf("%s: %d uses recorded, though the site got a part", name, uses)
		}
	}
}

func TestTextLikeAPlaceholderStays(t *testing.T) {
	for _, text := range []string{
		vault.PlaceholderPrefix, vault.PlaceholderPrefix + "UNKNOWN_URL", emailPlaceholder + "S", vault.PlaceholderPrefix + strings.Repeat("A", 400),
		vault.PlaceholderPrefix[:12],
	} {
		for _, length := range []int{len(text), -1} {
			f, token := newShop(t)
			if _, err := f.send(token, "SHOP_EMAIL", "POST", "/x", withBody("text/plain", iotest.OneByteReader(strings.NewReader(text)), length)); err != nil {
				t.Fatal(err)
			}
			if body, err := io.ReadAll(f.site.last(t).Body); string(body) != text || err != nil {
				t.Errorf("%.60q became %.60q, %v", text, body, err)
			}
		}
	}
	// One that only looks like the start of a name is followed by a real one.
	f, token := newShop(t)
	text := vault.PlaceholderPrefix + passwordPlaceholder
	if _, err := f.send(token, "SHOP_EMAIL", "POST", "/x", withBody("text/plain", iotest.OneByteReader(strings.NewReader(text)), -1)); err != nil {
		t.Fatal(err)
	}
	if body, _ := io.ReadAll(f.site.last(t).Body); string(body) != vault.PlaceholderPrefix+password {
		t.Errorf("the site got %q", body)
	}
}

// What a site was sent through one address must not come back through another
// one, also in a later request that does not use it.
func TestAnAnswerIsWithoutEverySecretOfItsHost(t *testing.T) {
	f, token := newShop(t)
	f.save(t, "SHOP_LONGER", service.Input{Value: "admin-value-and-more", BaseURL: "https://shop.example.com"})
	f.site.answer = func(service.UpstreamRequest) (service.Response, error) {
		return respond(200, email+"|"+password+"|admin-value|unencrypted-site|admin-value-and-more|elsewhere-value", "X-Echo", password), nil
	}
	response, err := f.send(token, "SHOP_EMAIL", "GET", "/me")
	if err != nil {
		t.Fatal(err)
	}
	stands := func(key string) string { return vault.PlaceholderPrefix + key + "_URL" }
	want := strings.Join([]string{
		emailPlaceholder, passwordPlaceholder, stands("SHOP_ADMIN"), stands("SHOP_PLAIN"), stands("SHOP_LONGER"), "elsewhere-value",
	}, "|")
	if body := read(t, response); body != want || response.Header.Get("X-Echo") != passwordPlaceholder {
		t.Fatalf("the agent got %q and %v", body, response.Header)
	}
}

func TestTheAuditLogNamesEverySecretOfARequest(t *testing.T) {
	f, token := newShop(t)
	withPassword := func(r *service.Request) { r.Header.Set("X-Password", passwordPlaceholder) }
	uses := func() int { return f.audit.count(coreaudit.ActionProjectProtectedSecretUse) }
	for i, step := range []struct {
		change func(*service.Request)
		uses   int
	}{{func(*service.Request) {}, 1}, {withPassword, 2}, {withPassword, 2}, {func(*service.Request) {}, 2}} {
		if _, err := f.send(token, "SHOP_EMAIL", "GET", "/me", step.change); err != nil || uses() != step.uses {
			t.Fatalf("read %d: %v, %d uses recorded, want %d", i, err, uses(), step.uses)
		}
	}
	last := f.audit.entries[len(f.audit.entries)-1]
	if last.Target.ID != "SHOP_EMAIL" || last.Target.Name != "SHOP_EMAIL, SHOP_PASSWORD · GET /me" {
		t.Fatalf("target = %+v", last.Target)
	}
}

func TestARequestEndsWithAnySecretItUses(t *testing.T) {
	f, token := newShop(t)
	var request context.Context
	f.site.started = func(ctx context.Context) { request = ctx }
	if _, err := f.send(token, "SHOP_EMAIL", "POST", "/stream", func(r *service.Request) { r.Header.Set("X-Password", passwordPlaceholder) }); err != nil {
		t.Fatal(err)
	}
	if err := f.Delete(context.Background(), projectID, "SHOP_ADMIN"); err != nil || request.Err() != nil {
		t.Fatalf("a secret it does not use was deleted: %v, %v", err, request.Err())
	}
	if err := f.Delete(context.Background(), projectID, "SHOP_PASSWORD"); err != nil || request.Err() == nil {
		t.Fatalf("a secret it uses was deleted: %v, %v", err, request.Err())
	}
}

// The value was read when the request began, and is no longer valid when its
// placeholder arrives.
func TestASecretDeletedMeanwhileIsNotSent(t *testing.T) {
	f, token := newShop(t)
	f.site.answer = func(sent service.UpstreamRequest) (service.Response, error) {
		if err := f.Delete(context.Background(), projectID, "SHOP_PASSWORD"); err != nil {
			t.Error(err)
		}
		body, err := io.ReadAll(sent.Body)
		if strings.Contains(string(body), password) {
			t.Error("the site got the value")
		}
		return service.Response{}, err
	}
	_, err := f.send(token, "SHOP_EMAIL", "POST", "/x", withBody("text/plain", strings.NewReader(passwordPlaceholder), -1))
	wantError(t, "a request with a deleted secret", err, vault.ErrChanged)
}

func TestGuideNamesTheSiteOfEverySecret(t *testing.T) {
	f := newFixture(t)
	if guide, err := f.Guide(context.Background(), projectID); guide != "" || err != nil {
		t.Fatalf("without secrets: %q, %v", guide, err)
	}
	f, _ = newShop(t)
	f.save(t, "HCLOUD_TOKEN", service.Input{Value: secret, BaseURL: "https://api.hetzner.cloud/v1"})
	guide, err := f.Guide(context.Background(), projectID)
	want := "Secrets of this project:\n\n" +
		"- `$ELSEWHERE` for `https://elsewhere.example.com`: send requests to `$ELSEWHERE_URL`\n" +
		"- `$HCLOUD_TOKEN` for `https://api.hetzner.cloud/v1`: send requests to `$HCLOUD_ENDPOINT`\n" +
		"- `$SHOP_ADMIN` for `https://shop.example.com/admin`: send requests to `$SHOP_ADMIN_URL`\n" +
		"- `$SHOP_EMAIL`, `$SHOP_PASSWORD` for `https://shop.example.com`: send requests to `$SHOP_EMAIL_URL`\n" +
		"- `$SHOP_PLAIN` for `http://shop.example.com`: send requests to `$SHOP_PLAIN_URL`"
	if err != nil || guide != want {
		t.Fatalf("guide = %s, %v", guide, err)
	}
}

func TestTwoSecretsOverHTTP(t *testing.T) {
	var got string
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = string(body)
		_, _ = w.Write(body)
	})
	s.save(t, "SHOP_EMAIL", service.Input{Value: email, BaseURL: "https://example.com"})
	s.save(t, "SHOP_PASSWORD", service.Input{Value: password, BaseURL: "https://example.com"})
	s.save(t, "ELSEWHERE", service.Input{Value: "elsewhere-value", BaseURL: "https://elsewhere.example.com"})
	address, body := s.variables(t)["SHOP_EMAIL_URL"]+"/api/login", `["`+emailPlaceholder+`","`+passwordPlaceholder+`"]`
	response, answer := call(t, "POST", address, body, "Content-Type", "application/json")
	if response.StatusCode != 200 || got != `["me+\"test\"@example.com","`+password+`"]` || answer != body {
		t.Fatalf("%d: the site got %q, the agent %q", response.StatusCode, got, answer)
	}
	got = ""
	response, answer = call(t, "POST", address, vault.PlaceholderPrefix+"ELSEWHERE_URL")
	if response.StatusCode != http.StatusBadRequest || got != "" || !strings.Contains(answer, "https://elsewhere.example.com") {
		t.Fatalf("another site's secret: %d %q, the site got %q", response.StatusCode, answer, got)
	}
}

func TestAnUnreadableSecretStopsOnlyRequestsThatNeedIt(t *testing.T) {
	f, token := newShop(t)
	path := filepath.Join(f.dataDir, "vault", string(projectID)+".json")
	stored, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// A value belongs to the site it was saved for.
	moved := regexp.MustCompile(`("SHOP_PASSWORD_URL"|"key": *"SHOP_PASSWORD",\s*"baseUrl": *"https://shop.example.com)"`).ReplaceAll(stored, []byte(`$1/x"`))
	if err := os.WriteFile(path, moved, 0o600); err != nil {
		t.Fatal(err)
	}
	f.Service = f.open(t)
	if _, err := f.send(token, "SHOP_EMAIL", "GET", "/me"); err != nil {
		t.Fatalf("without it: %v", err)
	}
	_, err = f.send(token, "SHOP_EMAIL", "GET", "/me", func(r *service.Request) { r.Header.Set("X-Password", passwordPlaceholder) })
	if wantError(t, "with it", err, vault.ErrUnreadable); errors.Is(err, vault.ErrOtherSite) {
		t.Errorf("the agent is told %q", err)
	}
}
