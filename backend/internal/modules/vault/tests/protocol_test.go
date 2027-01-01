package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/transport"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// protocolProvider stands in for the adapter after authorization.
type protocolProvider struct {
	ended chan struct{}
}

func (p protocolProvider) Serve(ctx context.Context, conn net.Conn, s vault.Secret, value string) error {
	defer close(p.ended)
	if value != secret || s.Username != "reader" {
		return vault.ErrAccess
	}
	if _, err := io.WriteString(conn, "connected"); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}

func (p protocolProvider) Do(_ context.Context, s vault.Secret, value string, in api.MailRequest) (api.MailResult, error) {
	if value != secret || s.Username != "user@example.com" || in.Action != "list" && in.Action != "archive" && in.Action != "trash" {
		return api.MailResult{}, errors.New(secret)
	}
	return api.MailResult{Messages: []api.MailMessage{{UID: 1}}}, nil
}

func protocolFixture(t *testing.T) (*fixture, protocolProvider) {
	t.Helper()
	f := newFixture(t)
	provider := protocolProvider{ended: make(chan struct{})}
	s, err := service.Open(f.dataDir, f.keyPath, service.Dependencies{Projects: f.directory, Authorizer: f.permissions, Upstream: f.site, BaseURL: f.baseURL, Audit: f.audit, Streams: provider, Mail: provider})
	if err != nil {
		t.Fatal(err)
	}
	f.Service = s
	f.directory.environment = s.Environment
	return f, provider
}

func TestSaveProjectMailThroughSettings(t *testing.T) {
	s := newServer(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected outbound request") })
	for _, protocol := range []string{"email", "smtp", "imap"} {
		input := map[string]any{"protocol": protocol, "host": "mail.example.com", "username": "user@example.com", "port": 993, "value": secret}
		if protocol == "email" {
			input["smtpPort"] = 465
		} else if protocol == "smtp" {
			input["port"] = 465
		}
		url := s.url + "/manage/" + strings.ToUpper(protocol)
		request, _ := json.Marshal(input)
		response, body := call(t, "PUT", url, string(request))
		if response.StatusCode != http.StatusOK || strings.Contains(body, "appId") || strings.Contains(body, secret) {
			t.Fatalf("%s project secret returned an unexpected response", protocol)
		}
		input["appId"] = "old-app"
		request, _ = json.Marshal(input)
		response, _ = call(t, "PUT", url, string(request))
		if response.StatusCode != http.StatusBadRequest {
			t.Fatal("accepted a stale request for app-only access")
		}
	}
}

func TestMailIsSharedByAuthorizedProjectApps(t *testing.T) {
	f, _ := protocolFixture(t)
	in := service.Input{Protocol: "email", Host: "mail.example.com", Port: 993, SMTPPort: 465, Username: "user@example.com", Value: secret}
	s := f.save(t, "MAIL", in)
	if len(f.variables(t)) != 0 {
		t.Fatal("mail variable")
	}
	if guide, err := f.Guide(t.Context(), projectID); err != nil || guide != "" {
		t.Fatal("mail exposed to agent")
	}
	f.save(t, "HTTP", newSecret())
	_, err := f.send(f.token(t), "MAIL", "POST", "")
	wantError(t, "wrong gateway", err, vault.ErrNotFound)
	scope := coreaccess.ProjectScope(string(projectID))
	f.permissions.appGrants = map[coreaccess.Check]bool{
		{Permission: "app.inbox.project-use", Scope: scope}:  true,
		{Permission: "app.inbox.send", Scope: scope}:         true,
		{Permission: "app.reader.project-use", Scope: scope}: true,
	}
	ctx := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("colleague@example.com"))
	get := api.MailRequest{Action: "accounts"}
	request := api.MailRequest{Account: "MAIL", Action: "list", Revision: s.Revision}
	for _, req := range []api.MailRequest{get, request} {
		for _, denied := range []struct {
			ctx          context.Context
			project, app string
		}{
			{ctx, string(projectID), "ungranted"},
			{ctx, string(otherProject), "inbox"},
			{t.Context(), string(projectID), "inbox"},
		} {
			_, err := f.ApplicationMail(denied.ctx, denied.project, denied.app, req)
			wantError(t, "mail scope", err, api.ErrMailUnavailable)
		}
	}
	for _, app := range []string{"inbox", "reader"} {
		result, err := f.ApplicationMail(ctx, string(projectID), app, get)
		if err != nil || len(result.Accounts) != 1 || result.Accounts[0].ID != "MAIL" || result.Accounts[0].Revision != s.Revision || s.Revision == "" {
			t.Fatalf("%s missing project mailbox", app)
		}
		opened, err := f.ApplicationMail(ctx, string(projectID), app, request)
		if err != nil || len(opened.Messages) != 1 {
			t.Fatalf("%s could not read project mailbox", app)
		}
	}
	// Even an app installed and allowed in both projects cannot reuse this login.
	f.permissions.appGrants[coreaccess.Check{Permission: "app.inbox.project-use", Scope: coreaccess.ProjectScope(string(otherProject))}] = true
	empty, err := f.ApplicationMail(ctx, string(otherProject), "inbox", get)
	if err != nil || len(empty.Accounts) != 0 {
		t.Fatal("mailbox visible in another project")
	}
	_, err = f.ApplicationMail(ctx, string(otherProject), "inbox", request)
	wantError(t, "cross-project read", err, api.ErrMailUnavailable)
	run := func(req api.MailRequest) (api.MailResult, error) {
		return f.ApplicationMail(ctx, string(projectID), "inbox", req)
	}
	for _, action := range []string{"archive", "trash"} {
		request.Action = action
		permission := coreaccess.Check{Permission: "app.inbox.organize", Scope: scope}
		f.permissions.appGrants[permission] = true
		if _, err := run(request); err != nil {
			t.Fatal(err)
		}
		delete(f.permissions.appGrants, permission)
		_, err = run(request)
		wantError(t, "revoked organize", err, api.ErrMailUnavailable)
	}
	request.Action = "send"
	before := len(f.audit.entries)
	_, err = f.ApplicationMail(ctx, string(projectID), "reader", request)
	wantError(t, "read-only grant", err, api.ErrMailUnavailable)
	if len(f.audit.entries) != before {
		t.Fatal("sent to provider without send permission")
	}
	_, err = run(request)
	wantError(t, "sanitized provider error", err, api.ErrMailUnavailable)
	audit, _ := json.Marshal(f.audit.entries)
	if strings.Contains(string(audit), secret) || !strings.Contains(string(audit), coreaudit.ActionProjectProtectedSecretUse) || !strings.Contains(string(audit), "mail.example.com:465") ||
		!strings.Contains(string(audit), "\"appId\":\"reader\"") || !strings.Contains(string(audit), "\"appId\":\"inbox\"") {
		t.Fatal("bad audit metadata")
	}
	request.Action = "list"
	in.Value = ""
	updated, err := f.Save(t.Context(), projectID, "MAIL", in, "other@example.com")
	if err != nil || updated.UpdatedBy != "other@example.com" || updated.Revision != s.Revision {
		t.Fatal("changing the editor changed the login")
	}
	if _, err = run(request); err != nil {
		t.Fatal("project login unreadable after edit")
	}
	for _, change := range []func(*service.Input){
		func(i *service.Input) { i.Host = "else.example.com" }, func(i *service.Input) { i.SMTPPort = 999 }, func(i *service.Input) { i.Username = "else@example.com" },
	} {
		next := in
		change(&next)
		_, err = f.Save(t.Context(), projectID, "MAIL", next, member)
		wantError(t, "redirect", err, vault.ErrValueRequired)
	}
	f.save(t, "MAIL", in)
	if _, err = run(request); err != nil {
		t.Fatal("unchanged login")
	}
	in.Value = "rotated"
	f.save(t, "MAIL", in)
	_, err = run(request)
	wantError(t, "stale revision", err, api.ErrMailUnavailable)
	f.permissions.denied = true
	_, err = run(get)
	wantError(t, "denied", err, api.ErrMailUnavailable)
}

func TestLoginFieldsAreAuthenticated(t *testing.T) {
	f, _ := protocolFixture(t)
	in := service.Input{Protocol: "postgresql", Host: "db.example.com", Port: 5432, Username: "reader", Database: "reports", Value: secret}
	f.save(t, "DATA", in)
	path := filepath.Join(f.dataDir, "vault", string(projectID)+".json")
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), secret) {
		t.Fatal("storage")
	}
	if err = os.WriteFile(path, []byte(strings.ReplaceAll(string(data), "reports", "another")), 0600); err != nil {
		t.Fatal(err)
	}
	err = f.Stream(t.Context(), f.token(t), "DATA", container, nil)
	wantError(t, "modified database", err, vault.ErrUnreadable)
}

func TestStreamRequiresContainerAndStopsOnChange(t *testing.T) {
	for _, change := range []string{"delete", "rotate"} {
		t.Run(change, func(t *testing.T) {
			f, p := protocolFixture(t)
			in := service.Input{Protocol: "mysql", Host: "db.example.com", Port: 3306, Username: "reader", Database: "reports", Value: secret}
			f.save(t, "DATA", in)
			if f.variables(t)["DATA"] != "" {
				t.Fatal("unexpected placeholder")
			}
			token := f.token(t)
			for _, ip := range []string{"10.20.1.1", "8.8.8.8"} {
				err := f.Stream(t.Context(), token, "DATA", ip, nil)
				wantError(t, "container check", err, vault.ErrInvalidAddress)
			}
			err := f.Stream(t.Context(), token+"other", "DATA", container, nil)
			wantError(t, "signature", err, vault.ErrInvalidAddress)
			mux := http.NewServeMux()
			transport.NewGateway(f.Service).RegisterRoutes(mux)
			server := httptest.NewServer(mux)
			defer server.Close()
			url := fmt.Sprintf("%s%s%s/DATA", server.URL, vault.GatewayRoute, token)
			request, _ := http.NewRequestWithContext(t.Context(), "GET", url, nil)
			request.Header.Set("X-Forwarded-For", container)
			request.Header.Set("Connection", "Upgrade")
			request.Header.Set("Upgrade", "remote-vault")
			res, err := server.Client().Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			buf := make([]byte, len("connected"))
			if res.StatusCode != 101 {
				t.Fatal(res.StatusCode)
			}
			if _, err = io.ReadFull(res.Body, buf); err != nil || string(buf) != "connected" {
				t.Fatal("bridge", err)
			}
			if change == "rotate" {
				in.Value = "new"
				f.save(t, "DATA", in)
			} else if err = f.Delete(t.Context(), projectID, "DATA"); err != nil {
				t.Fatal(err)
			}
			select {
			case <-p.ended:
			case <-time.After(2 * time.Second):
				t.Fatal("still connected")
			}
		})
	}
}

func TestInvalidLoginsAreRejected(t *testing.T) {
	f := newFixture(t)
	for _, in := range []service.Input{
		{Protocol: "tcp"}, {Protocol: "http", BaseURL: "https://example.com", Port: 443},
		{Protocol: "ssh", Host: "example.com", Username: "test", Port: 22, HostKey: "wrong"},
		{Protocol: "email", Host: "example.com", Port: 993, Username: "a@example.com"},
		{Protocol: "smtp", Host: "https://example.com", Port: 465, Username: "a@example.com"},
		{Protocol: "mysql", Host: "example.com", Port: 3306, Username: "root", Database: "a\nb"},
	} {
		in.Value = secret
		if _, err := f.Save(t.Context(), projectID, "TEST", in, member); err == nil {
			t.Errorf("accepted invalid %q", in.Protocol)
		}
	}
}
