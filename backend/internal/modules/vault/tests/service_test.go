package tests

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

func TestARunGetsPlaceholdersAndTheSiteGetsTheValue(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("GET /**"))
	variables, token, revoke := f.grant(t, member)
	defer revoke()

	if variables["API_TOKEN"] != "protected-by-remote-send-requests-to-API_TOKEN_URL" ||
		variables["API_TOKEN_URL"] != "https://remote.test/vault-gateway/"+token+"/API_TOKEN" || len(variables) != 2 {
		t.Fatalf("variables = %v", variables)
	}
	response, err := f.send(token, "API_TOKEN", "GET", "/servers/a%20b", func(r *service.Request) {
		r.RawQuery = "page=2&sort=a+b"
		r.Header.Set("Authorization", "Bearer "+variables["API_TOKEN"])
	})
	if err != nil || read(t, response) != "ok" {
		t.Fatalf("response = %+v, %v", response, err)
	}
	sent := f.site.last(t)
	if sent.URL.String() != "https://api.example.com/v1/servers/a%20b?page=2&sort=a+b" || sent.Header.Get("Authorization") != "Bearer "+secret {
		t.Fatalf("site got %s %v", sent.URL, sent.Header)
	}
}

func TestEveryLoginMethod(t *testing.T) {
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+secret))
	for _, tc := range []struct {
		name  string
		auth  vault.Auth
		query string
		check func(service.UpstreamRequest) bool
	}{
		{"basic", vault.Auth{Type: vault.AuthBasic, Name: "x-access-token"}, "", func(r service.UpstreamRequest) bool {
			return r.Header.Get("Authorization") == basic
		}},
		{"header", vault.Auth{Type: vault.AuthHeader, Name: "X-Api-Key"}, "", func(r service.UpstreamRequest) bool {
			return r.Header.Get("X-Api-Key") == secret && r.Header.Get("Authorization") == ""
		}},
		{"query", vault.Auth{Type: vault.AuthQuery, Name: "key"}, "a=1&key=&b=%20", func(r service.UpstreamRequest) bool {
			return r.URL.RawQuery == "a=1&b=%20&key=s3cr3t%2Fvalue%2Bwith%3Dsigns"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			input := bearer("GET /**")
			input.Auth = tc.auth
			f.save(t, "KEY", input)
			_, token, _ := f.grant(t, member)
			if _, err := f.send(token, "KEY", "GET", "/x", func(r *service.Request) { r.RawQuery = tc.query }); err != nil {
				t.Fatal(err)
			}
			if sent := f.site.last(t); !tc.check(sent) {
				t.Fatalf("site got %s %v", sent.URL, sent.Header)
			}
		})
	}
}

// Sites such as Cloudflare Pages answer with a short-lived token for the
// uploads that follow. That token must arrive, and the value must not.
func TestARequestWithItsOwnLoginKeepsIt(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("* /**"))
	_, token, _ := f.grant(t, member)
	if _, err := f.send(token, "API_TOKEN", "POST", "/upload", func(r *service.Request) {
		r.Header.Set("Authorization", "Bearer upload-token")
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.site.last(t).Header["Authorization"]; len(got) != 1 || got[0] != "Bearer upload-token" {
		t.Fatalf("Authorization = %v", got)
	}
}

func TestRequestsOutsideTheRulesNeverReachTheSite(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("GET /servers/**"))
	_, token, _ := f.grant(t, member)
	for _, tc := range []struct {
		method, path string
		want         error
	}{
		{"POST", "/servers", vault.ErrNotAllowed},
		{"DELETE", "/servers/1", vault.ErrNotAllowed},
		{"GET", "/keys", vault.ErrNotAllowed},
		{"GET", "/servers/%2e%2e/keys", vault.ErrInvalidRequest},
		{"GET", ".evil.example/servers", vault.ErrNotAllowed},
		{"TRACE", "/servers", vault.ErrMethod},
		{"CONNECT", "/servers", vault.ErrMethod},
		{"get", "/servers", vault.ErrMethod},
	} {
		_, err := f.send(token, "API_TOKEN", tc.method, tc.path)
		wantError(t, tc.method+" "+tc.path, err, tc.want)
	}
	_, err := f.send(token, "API_TOKEN", "GET", "/servers", func(r *service.Request) { r.Header.Set("Upgrade", "websocket") })
	wantError(t, "upgrade", err, vault.ErrMethod)
	if len(f.site.requests) != 0 {
		t.Fatalf("the site got %d requests", len(f.site.requests))
	}
	if _, err := f.send(token, "API_TOKEN", "POST", "/servers"); err == nil || !strings.Contains(err.Error(), "GET /servers/**") {
		t.Fatalf("a refusal should list what is allowed: %v", err)
	}
	if refused := f.audit.count(coreaudit.ActionProjectProtectedSecretRefuse); refused != 10 {
		t.Fatalf("recorded %d refusals, want 10", refused)
	}
}

// With "* /**" the path check alone stands between a request and another host.
func TestAPathCannotChangeTheSite(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("* /**"))
	_, token, _ := f.grant(t, member)
	for _, path := range []string{".evil.example/x", "@evil.example/x", ":443@evil.example"} {
		_, err := f.send(token, "API_TOKEN", "GET", path)
		wantError(t, path, err, vault.ErrInvalidRequest)
	}
}

func TestAgentHeadersThatCouldChangeTheRequestAreDropped(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("GET /**"))
	_, token, _ := f.grant(t, member)
	if _, err := f.send(token, "API_TOKEN", "GET", "/", func(r *service.Request) {
		for name, value := range map[string]string{
			"Connection": "Authorization, X-Custom", "X-Custom": "1", "Accept-Encoding": "br", "Cookie": "session=1",
			"X-Http-Method-Override": "DELETE", "X-Forwarded-Host": "evil", "Sec-Ch-Ua": "x", "Accept": "text/plain",
			"Range": "bytes=0-9", "If-Range": "x", "X-Original-Url": "/admin", "X-Rewrite-Url": "/admin", "X_http_method_override": "DELETE",
		} {
			r.Header.Set(name, value)
		}
	}); err != nil {
		t.Fatal(err)
	}
	header := f.site.last(t).Header
	if header.Get("Accept") != "text/plain" || header.Get("Authorization") != "Bearer "+secret || len(header) != 2 {
		t.Fatalf("site got headers %v", header)
	}
}

func TestAGrantEndsWithItsRun(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("GET /**"))
	_, token, revoke := f.grant(t, member)
	if _, err := f.send(token, "API_TOKEN", "GET", "/"); err != nil {
		t.Fatal(err)
	}
	_, err := f.send(token, "OTHER", "GET", "/")
	wantError(t, "unknown key", err, vault.ErrNotFound)
	_, err = f.send("wrong", "API_TOKEN", "GET", "/")
	wantError(t, "unknown grant", err, vault.ErrInvalidGrant)
	for _, ip := range []string{"203.0.113.9", "2001:db8::1", "", "unknown"} {
		_, err = f.send(token, "API_TOKEN", "GET", "/", func(r *service.Request) { r.ClientIP = ip })
		wantError(t, "from "+ip, err, vault.ErrInvalidGrant)
	}
	revoke()
	_, err = f.send(token, "API_TOKEN", "GET", "/")
	wantError(t, "after the run", err, vault.ErrInvalidGrant)

	_, token, _ = f.grant(t, member)
	f.now = f.now.Add(vault.GrantTTL)
	_, err = f.send(token, "API_TOKEN", "GET", "/")
	wantError(t, "after four hours", err, vault.ErrInvalidGrant)
}

func TestLosingAccessOrTheSecretTakesEffectDuringARun(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("GET /**"))
	_, token, _ := f.grant(t, member)
	_, adminToken, _ := f.grant(t, "admin@example.com")

	f.directory.members[member] = false
	_, err := f.send(token, "API_TOKEN", "GET", "/")
	wantError(t, "removed member", err, vault.ErrAccess)
	f.directory.members[member], f.directory.registered[member] = true, false
	_, err = f.send(token, "API_TOKEN", "GET", "/")
	wantError(t, "removed user", err, vault.ErrAccess)
	if _, err := f.send(adminToken, "API_TOKEN", "GET", "/"); err != nil {
		t.Fatalf("administrator: %v", err)
	}
	if err := f.Delete(context.Background(), projectID, "API_TOKEN"); err != nil {
		t.Fatal(err)
	}
	_, err = f.send(adminToken, "API_TOKEN", "GET", "/")
	wantError(t, "deleted secret", err, vault.ErrNotFound)
}

// A request that is still open when its run, or the secret it uses, ends must
// end too. Otherwise an agent keeps a connection with the login for later.
func TestRequestsInProgressEndWithTheirRunOrSecret(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		stop func(f *fixture, revoke func())
		ends bool
	}{
		"run ended":      {func(_ *fixture, revoke func()) { revoke() }, true},
		"secret deleted": {func(f *fixture, _ func()) { _ = f.Delete(ctx, projectID, "API_TOKEN") }, true},
		"rules changed": {func(f *fixture, _ func()) {
			_, _ = f.Save(ctx, projectID, "API_TOKEN", bearer("GET /other"), member)
		}, true},
		"project deleted":      {func(f *fixture, _ func()) { _ = f.DeleteProject(ctx, projectID) }, true},
		"other secret deleted": {func(f *fixture, _ func()) { _ = f.Delete(ctx, projectID, "OTHER") }, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.save(t, "API_TOKEN", bearer("* /**"))
			f.save(t, "OTHER", bearer("* /**"))
			_, token, revoke := f.grant(t, member)
			var request context.Context
			f.site.started = func(ctx context.Context) { request = ctx }
			response, err := f.send(token, "API_TOKEN", "POST", "/stream")
			if err != nil || request.Err() != nil {
				t.Fatalf("before: %v, %v", err, request.Err())
			}
			tc.stop(f, revoke)
			if ended := request.Err() != nil; ended != tc.ends {
				t.Fatalf("ended = %v, want %v", ended, tc.ends)
			}
			if err := response.Body.Close(); err != nil || request.Err() == nil {
				t.Fatalf("after closing: %v, %v", err, request.Err())
			}
		})
	}
}

// An agent must neither fill the log with refusals nor use them up to hide
// what it changes afterwards.
func TestOneRunCanNeitherFillNorBlindTheAuditLog(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("GET /**", "DELETE /servers/*"))
	_, token, _ := f.grant(t, member)
	for i := range vault.MaxRefusalsRecorded + 50 {
		key := "API_TOKEN"
		if i%2 == 0 {
			key = "UNKNOWN"
		}
		_, _ = f.send(token, key, "POST", "/refused")
	}
	if got := f.audit.count(coreaudit.ActionProjectProtectedSecretRefuse); got != vault.MaxRefusalsRecorded {
		t.Fatalf("recorded %d refusals, want %d", got, vault.MaxRefusalsRecorded)
	}
	f.audit.entries = nil
	for range vault.MaxChangesPerRun {
		if _, err := f.send(token, "API_TOKEN", "DELETE", "/servers/1"); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.audit.count(coreaudit.ActionProjectProtectedSecretUse); got != vault.MaxChangesPerRun {
		t.Fatalf("recorded %d changes, want %d", got, vault.MaxChangesPerRun)
	}
	sent := len(f.site.requests)
	_, err := f.send(token, "API_TOKEN", "DELETE", "/servers/1")
	wantError(t, "a change too many", err, vault.ErrTooManyChanges)
	if len(f.site.requests) != sent {
		t.Fatal("an unrecorded change reached the site")
	}
	if _, err := f.send(token, "API_TOKEN", "GET", "/servers"); err != nil {
		t.Fatalf("reading after that: %v", err)
	}
}

func TestAChangeWithoutAnAnswerIsRecorded(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("* /**"))
	f.site.answer = func(service.UpstreamRequest) (service.Response, error) {
		return service.Response{}, errors.New("reset")
	}
	_, token, _ := f.grant(t, member)
	_, _ = f.send(token, "API_TOKEN", "POST", "/orders")
	if got := f.audit.count(coreaudit.ActionProjectProtectedSecretUse); got != 1 {
		t.Fatalf("recorded %d, want the attempt", got)
	}
}

func TestAGetWithABodyIsRefused(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("* /**"))
	_, token, _ := f.grant(t, member)
	for _, length := range []int64{5, -1} {
		_, err := f.send(token, "API_TOKEN", "GET", "/", func(r *service.Request) { r.ContentLength = length })
		wantError(t, "GET with a body", err, vault.ErrInvalidRequest)
	}
}

func TestRunsWithoutProtectedSecretsGetNothing(t *testing.T) {
	f := newFixture(t)
	if variables, revoke, err := f.GrantRun(context.Background(), projectID, member); variables != nil || revoke != nil || err != nil {
		t.Fatalf("empty project = %v, %v", variables, err)
	}
	f.save(t, "API_TOKEN", bearer("GET /**"))
	if variables, _, err := f.GrantRun(context.Background(), projectID, ""); variables != nil || err != nil {
		t.Fatalf("run without a user = %v, %v", variables, err)
	}
	if variables, _, err := f.GrantRun(context.Background(), "aaaaaaaaaaa2", member); variables != nil || err != nil {
		t.Fatalf("other project = %v, %v", variables, err)
	}
}

func TestTheValueMustBeEnteredAgainToSendItElsewhere(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.save(t, "API_TOKEN", bearer("GET /**"))

	keep := bearer("GET /**", "POST /servers")
	keep.Value = ""
	keep.BaseURL = "HTTPS://API.example.com:443/v1/"
	if saved := f.save(t, "API_TOKEN", keep); saved.BaseURL != "https://api.example.com/v1" || len(saved.Rules) != 2 {
		t.Fatalf("saved = %+v", saved)
	}
	_, token, _ := f.grant(t, member)
	if _, err := f.send(token, "API_TOKEN", "POST", "/servers"); err != nil || f.site.last(t).Header.Get("Authorization") != "Bearer "+secret {
		t.Fatalf("kept value was not used: %v", err)
	}

	for name, change := range map[string]func(*service.Input){
		"site":    func(in *service.Input) { in.BaseURL = "https://evil.example/v1" },
		"path":    func(in *service.Input) { in.BaseURL = "https://api.example.com/v2" },
		"method":  func(in *service.Input) { in.Auth = vault.Auth{Type: vault.AuthQuery, Name: "q"} },
		"newname": func(in *service.Input) {},
	} {
		input := keep
		change(&input)
		key := "API_TOKEN"
		if name == "newname" {
			key = "NEW_TOKEN"
			input.AddressVariable = "NEW_ADDRESS"
		}
		_, err := f.Save(ctx, projectID, key, input, member)
		wantError(t, name, err, vault.ErrValueRequired)
	}
}

func TestInvalidInputIsRefused(t *testing.T) {
	f := newFixture(t)
	f.save(t, "TAKEN", bearer("GET /**"))
	f.directory.plain["PLAIN"] = true
	for name, tc := range map[string]struct {
		key    string
		change func(*service.Input)
		want   error
	}{
		"key":              {"1BAD", nil, vault.ErrInvalidKey},
		"reserved key":     {"PATH", nil, vault.ErrReservedKey},
		"plain secret":     {"PLAIN", nil, vault.ErrPlainSecret},
		"plain variable":   {"KEY", func(in *service.Input) { in.AddressVariable = "PLAIN" }, vault.ErrPlainSecret},
		"variable is key":  {"KEY", func(in *service.Input) { in.AddressVariable = "KEY" }, vault.ErrInvalidVariable},
		"remote variable":  {"KEY", func(in *service.Input) { in.AddressVariable = "REMOTE_APPLICATION_GRANT" }, vault.ErrInvalidVariable},
		"taken variable":   {"KEY", func(in *service.Input) { in.AddressVariable = "TAKEN_URL" }, vault.ErrVariableTaken},
		"variable as key":  {"TAKEN_URL", nil, vault.ErrVariableTaken},
		"http":             {"KEY", func(in *service.Input) { in.BaseURL = "http://api.example.com" }, vault.ErrInvalidSite},
		"login in site":    {"KEY", func(in *service.Input) { in.BaseURL = "https://a:b@api.example.com" }, vault.ErrInvalidSite},
		"query in site":    {"KEY", func(in *service.Input) { in.BaseURL = "https://api.example.com/?a" }, vault.ErrInvalidSite},
		"parent in site":   {"KEY", func(in *service.Input) { in.BaseURL = "https://api.example.com/a/../b" }, vault.ErrInvalidSite},
		"no host":          {"KEY", func(in *service.Input) { in.BaseURL = "https:///x" }, vault.ErrInvalidSite},
		"unknown login":    {"KEY", func(in *service.Input) { in.Auth.Type = "cookie" }, vault.ErrInvalidAuth},
		"no username":      {"KEY", func(in *service.Input) { in.Auth.Type = vault.AuthBasic }, vault.ErrInvalidAuth},
		"bad header":       {"KEY", func(in *service.Input) { in.Auth = vault.Auth{Type: vault.AuthHeader, Name: "X: y"} }, vault.ErrInvalidAuth},
		"host header":      {"KEY", func(in *service.Input) { in.Auth = vault.Auth{Type: vault.AuthHeader, Name: "Host"} }, vault.ErrInvalidAuth},
		"no rules":         {"KEY", func(in *service.Input) { in.Rules = []string{" "} }, vault.ErrRulesRequired},
		"bad rule":         {"KEY", func(in *service.Input) { in.Rules = []string{"nope"} }, vault.ErrInvalidRule},
		"short value":      {"KEY", func(in *service.Input) { in.Value = "Winter2026!" }, vault.ErrInvalidValue},
		"non-ASCII value":  {"KEY", func(in *service.Input) { in.Value = "pässwörd-pässwörd" }, vault.ErrInvalidValue},
		"multi-line value": {"KEY", func(in *service.Input) { in.Value = "first line\nsecond line" }, vault.ErrInvalidValue},
	} {
		input := bearer("GET /**")
		if tc.change != nil {
			tc.change(&input)
		}
		_, err := f.Save(context.Background(), projectID, tc.key, input, member)
		wantError(t, name, err, tc.want)
		if err != nil && strings.Contains(err.Error(), secret) {
			t.Errorf("%s: the error contains the value", name)
		}
	}
}

func TestManagingNeedsPermission(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("GET /**"))
	f.permissions.denied = true
	ctx := context.Background()
	_, err := f.List(ctx, projectID)
	wantError(t, "list", err, coreaccess.ErrDenied)
	_, err = f.Save(ctx, projectID, "API_TOKEN", bearer("* /**"), member)
	wantError(t, "save", err, coreaccess.ErrDenied)
	wantError(t, "delete", f.Delete(ctx, projectID, "API_TOKEN"), coreaccess.ErrDenied)
}

func TestTheAuditLogTellsWhatHappenedWithoutTheValue(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("* /**"))
	_, token, _ := f.grant(t, member)
	for range 3 {
		if _, err := f.send(token, "API_TOKEN", "GET", "/list"); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := f.send(token, "API_TOKEN", "POST", "/create"); err != nil {
			t.Fatal(err)
		}
	}
	if sets, uses := f.audit.count(coreaudit.ActionProjectProtectedSecretSet), f.audit.count(coreaudit.ActionProjectProtectedSecretUse); sets != 1 || uses != 3 {
		t.Fatalf("recorded %d changes and %d uses, want 1 and 3", sets, uses)
	}
	last := f.audit.entries[len(f.audit.entries)-1]
	if last.Target.Type != coreaudit.TargetSecret || last.Target.ID != "API_TOKEN" || last.Target.Name != "API_TOKEN · POST /create" {
		t.Fatalf("target = %+v", last.Target)
	}
	if last.Actor.Email != member || last.ProjectID != string(projectID) || last.Meta["path"] != "/create" || last.Meta["status"] != 200 {
		t.Fatalf("entry = %+v", last)
	}
}

func TestValuesAreEncryptedAndBoundToTheirDestination(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("GET /**"))
	path := filepath.Join(f.dataDir, "vault", string(projectID)+".json")
	stored, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, form := range []string{secret, base64.StdEncoding.EncodeToString([]byte(secret))} {
		if strings.Contains(string(stored), form) {
			t.Fatal("the file contains the value")
		}
	}
	for _, private := range []string{path, f.keyPath} {
		if info, err := os.Stat(private); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v %v", private, info.Mode(), err)
		}
	}

	reopened := f.open(t)
	variables, _, err := reopened.GrantRun(context.Background(), projectID, member)
	if err != nil || len(variables) != 2 {
		t.Fatalf("after a restart: %v, %v", variables, err)
	}

	send := func(vaultService *service.Service) error {
		f.Service = vaultService
		_, token, _ := f.grant(t, member)
		_, err := f.send(token, "API_TOKEN", "GET", "/")
		return err
	}
	if err := send(reopened); err != nil {
		t.Fatalf("after a restart: %v", err)
	}
	// Someone who can edit the file, but not read the key, cannot redirect it.
	if err := os.WriteFile(path, []byte(strings.Replace(string(stored), "api.example.com", "evil.example", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, "redirected record", send(f.open(t)), vault.ErrUnreadable)
	if err := os.WriteFile(path, stored, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.keyPath); err != nil {
		t.Fatal(err)
	}
	wantError(t, "lost key", send(f.open(t)), vault.ErrUnreadable)
	if err := os.WriteFile(f.keyPath, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := send(f.open(t)); err == nil || errors.Is(err, vault.ErrUnreadable) {
		t.Fatalf("damaged key = %v", err)
	}
}

func TestDeletingAProjectRemovesItsSecrets(t *testing.T) {
	f := newFixture(t)
	f.save(t, "API_TOKEN", bearer("GET /**"))
	ctx := context.Background()
	if protected, err := f.Protects(ctx, projectID, "API_TOKEN"); !protected || err != nil {
		t.Fatalf("Protects = %v, %v", protected, err)
	}
	if err := f.DeleteProject(ctx, projectID); err != nil {
		t.Fatal(err)
	}
	if protected, _ := f.Protects(ctx, projectID, "API_TOKEN"); protected {
		t.Fatal("the secret survived its project")
	}
	if _, err := os.Stat(filepath.Join(f.dataDir, "vault", string(projectID)+".json")); !os.IsNotExist(err) {
		t.Fatalf("file: %v", err)
	}
	if err := f.DeleteProject(ctx, projectID); err != nil {
		t.Fatalf("deleting again: %v", err)
	}
}

func TestGitRemotesGoThroughTheGateway(t *testing.T) {
	f := newFixture(t)
	input := bearer("PUSH /repo")
	input.BaseURL, input.Auth = "https://github.com/owner", vault.Auth{Type: vault.AuthBasic, Name: "x-access-token"}
	f.save(t, "GIT_TOKEN", input)
	f.save(t, "API_TOKEN", bearer("GET /**"))
	variables, _, _ := f.grant(t, member)
	want := map[string]string{
		"GIT_CONFIG_COUNT":   "3",
		"GIT_CONFIG_KEY_0":   "url." + variables["GIT_TOKEN_URL"] + "/.insteadOf",
		"GIT_CONFIG_VALUE_0": "https://github.com/owner/",
		"GIT_CONFIG_VALUE_1": "git@github.com:owner/",
		"GIT_CONFIG_VALUE_2": "ssh://git@github.com/owner/",
	}
	for name, value := range want {
		if variables[name] != value {
			t.Errorf("%s = %q, want %q", name, variables[name], value)
		}
	}
}
