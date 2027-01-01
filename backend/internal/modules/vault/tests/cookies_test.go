package tests

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/textproto"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// A tool that keeps cookies stays signed in, at the site that set them only.
func TestALoginWithACookieWorks(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch body, _ := io.ReadAll(r.Body); {
		case r.URL.Path == "/login" && string(body) == `{"password":"`+secret+`"}`:
			w.Header().Add("Set-Cookie", "session=signed-in; Domain="+r.Host+"; Path=/; HttpOnly; SameSite=Lax")
			http.Redirect(w, r, "/account", http.StatusSeeOther)
		case r.URL.Path == "/login":
			http.Error(w, "wrong password", http.StatusUnauthorized)
		default:
			_, _ = io.WriteString(w, "cookie "+r.Header.Get("Cookie")+" login "+r.Header.Get("Authorization"))
		}
	})
	s.save(t, "SHOP_PASSWORD", secretFor("https://example.com"))
	s.save(t, "OTHER", secretFor("http://example.com"))
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	variables := s.variables(t)

	// The site's redirect after the login is followed as well.
	response, err := client.Post(variables["SHOP_PASSWORD_URL"]+"/login", "application/json", strings.NewReader(`{"password":"`+variables["SHOP_PASSWORD"]+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if body, _ := io.ReadAll(response.Body); string(body) != "cookie session=signed-in login " {
		t.Fatalf("after the login the site got %q", body)
	}
	other, err := client.Get(variables["OTHER_URL"] + "/account")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Body.Close()
	if body, _ := io.ReadAll(other.Body); !strings.HasPrefix(string(body), "cookie  login Bearer ") {
		t.Fatalf("another site got %q", body)
	}
}

func TestACookieIsTiedToTheAddressOfItsSite(t *testing.T) {
	for _, tc := range []struct {
		name, path, cookie, want string
	}{
		{"whole site", "/a/b", "a=1; Path=/", "a=1; Path=GATEWAY"},
		{"the saved folder", "/a/b", "a=1; Path=/v1/", "a=1; Path=GATEWAY"},
		{"a folder below", "/", "a=1; path=/v1/admin; Secure", "a=1; Secure; Path=GATEWAY/admin"},
		{"no path", "/a/b", "a=1", "a=1; Path=GATEWAY/a"},
		{"no path at the top", "/login", "a=1", "a=1; Path=GATEWAY"},
		{"no path and no request path", "", "a=1", "a=1; Path=GATEWAY"},
		{"an invalid path", "/a/b", "a=1; Path=x", "a=1; Path=GATEWAY/a"},
		{"the last path counts", "/", "a=1; Path=/v1/x; Path=/v1/y", "a=1; Path=GATEWAY/y"},
		{"the site's domain", "/", "a=b=c; Domain=.example.com; Max-Age=60; HttpOnly; Path=/", "a=b=c; Max-Age=60; HttpOnly; Path=GATEWAY"},
		{"a whole-host name", "/", "__Host-csrf=1; Secure; Path=/", "Gateway-Host-csrf=1; Secure; Path=GATEWAY"},
		{"the value", "/", "a=" + secret + "; Path=/", "a=" + placeholder + "; Path=GATEWAY"},
		{"another folder of the host", "/", "a=1; Path=/v2", ""},
		{"a folder with a similar name", "/", "a=1; Path=/v10", ""},
	} {
		f := newFixture(t)
		f.save(t, "API_TOKEN", newSecret())
		f.site.answer = func(service.UpstreamRequest) (service.Response, error) {
			return respond(200, "", "Set-Cookie", tc.cookie), nil
		}
		token := f.token(t)
		response, err := f.send(token, "API_TOKEN", "GET", tc.path)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		want := strings.ReplaceAll(tc.want, "GATEWAY", "/vault-gateway/"+token+"/API_TOKEN")
		if got := strings.Join(response.Header["Set-Cookie"], " | "); got != want {
			t.Errorf("%s: cookie = %q, want %q", tc.name, got, want)
		}
	}
}

func TestEveryCookieOfAnAnswerIsPassedOn(t *testing.T) {
	response, err := answered(t, respond(200, "", "Set-Cookie", "a=1; Path=/", "Set-Cookie", "b=2; Path=/"))
	if got := response.Header["Set-Cookie"]; err != nil || len(got) != 2 || !strings.HasPrefix(got[0], "a=1; Path=/vault-gateway/") || !strings.HasPrefix(got[1], "b=2; Path=/vault-gateway/") {
		t.Fatalf("cookies = %q, %v", got, err)
	}
}

func TestTheSiteGetsItsCookiesAndNeverRemotes(t *testing.T) {
	usual := "Bearer " + secret
	for _, tc := range []struct {
		name, cookie, want, login string
	}{
		{"a session", "a=1; session=x=y", "a=1; session=x=y", ""},
		{"a whole-host name", "Gateway-Host-csrf=1", "__Host-csrf=1", ""},
		{"Remote's session", "remote_session=1", "", usual},
		{"Remote's beside the site's", "a=1; remote_session=1;remote_2fa_pending=2; remote_oauth_state=3; __Secure-remote_apple_state=4; b=2", "a=1; b=2", ""},
		{"a saved session of another Remote", "remote_session=" + placeholder, "remote_session=" + secret, ""},
		{"the value returned in a cookie", "a=" + placeholder, "a=" + secret, ""},
		{"only a load balancer's", "__cf_bm=1; _cfuvid=2", "__cf_bm=1; _cfuvid=2", usual},
		{"a load balancer's beside a session", "__cf_bm=1; session=2", "__cf_bm=1; session=2", ""},
		{"nothing", " ; ", "", usual},
	} {
		f := newFixture(t)
		f.save(t, "API_TOKEN", newSecret())
		if _, err := f.send(f.token(t), "API_TOKEN", "GET", "/", func(r *service.Request) {
			r.Header = textproto.MIMEHeader{"Cookie": {tc.cookie}}
		}); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		header := f.site.last(t).Header
		if _, sent := header["Cookie"]; header.Get("Cookie") != tc.want || sent != (tc.want != "") || header.Get("Authorization") != tc.login {
			t.Errorf("%s: the site got %v, want %q and %q", tc.name, header, tc.want, tc.login)
		}
	}
}
