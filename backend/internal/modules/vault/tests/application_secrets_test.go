package tests

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

func TestApplicationSecrets(t *testing.T) {
	f, provider := protocolFixture(t)
	web := f.save(t, "SITE", newSecret())
	db := service.Input{Protocol: "postgresql", Host: "db.example.com", Port: 5432, Database: "reports", Username: "reader", Value: secret}
	f.save(t, "DB", db)
	f.save(t, "MAIL", service.Input{Protocol: "email", Host: "mail.example.com", Username: "user@example.com", Port: 993, SMTPPort: 465, Value: secret})
	f.permissions.appGrants = map[coreaccess.Check]bool{
		{Permission: "app.client.project-use", Scope: coreaccess.ProjectScope(string(projectID))}: true,
	}
	ctx := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor(member))
	id := string(projectID)
	info, err := f.ApplicationList(ctx, id, "client")
	if err != nil || len(info) != 3 || strings.Contains(fmt.Sprint(info), secret) {
		t.Fatal("expected metadata only", err)
	}
	for _, entry := range info {
		switch entry.Key {
		case "SITE":
			if entry.Protocol != "http" || entry.Placeholder != web.Placeholder() {
				t.Fatal("missing HTTP handle")
			}
		case "MAIL", "DB":
			if entry.Placeholder != "" || entry.Revision == "" {
				t.Fatal("unexpected credential information")
			}
		default:
			t.Fatal("unknown record")
		}
	}
	f.site.answer = func(request service.UpstreamRequest) (service.Response, error) {
		if request.Header.Get("Authorization") != "Bearer "+secret || request.URL.String() != web.BaseURL+"/tasks" {
			t.Error("authentication or destination")
		}
		return respond(200, "prefix "+secret+" suffix", "X-Site", secret), nil
	}
	query := api.SecretHTTPRequest{Key: "SITE", Method: "GET", Path: "/tasks"}
	result, err := f.ApplicationHTTP(ctx, id, "client", query)
	if err != nil || result.Status != 200 || strings.Contains(string(result.Body), secret) || strings.Contains(fmt.Sprint(result.Header), secret) {
		t.Fatal("redaction", err)
	}
	for _, key := range []string{"DB", "MAIL", "UNKNOWN"} {
		bad := query
		bad.Key = key
		if _, err := f.ApplicationHTTP(ctx, id, "client", bad); !errors.Is(err, api.ErrSecretUnavailable) {
			t.Fatal("non-HTTP handle")
		}
	}
	for _, key := range []string{"SITE", "MAIL", "UNKNOWN"} {
		if _, err := f.ApplicationDial(ctx, id, "client", key); !errors.Is(err, api.ErrSecretUnavailable) {
			t.Fatal("non-stream handle")
		}
	}
	conn, err := f.ApplicationDial(ctx, id, "client", "DB")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	buffer := make([]byte, len("connected"))
	if _, err := io.ReadFull(conn, buffer); err != nil || string(buffer) != "connected" {
		t.Fatal("stream", err)
	}
	db.Value = "rotated"
	f.save(t, "DB", db)
	select {
	case <-provider.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("rotation did not cancel stream")
	}
	denied := func(ctx context.Context, id, app string) {
		t.Helper()
		if _, err := f.ApplicationList(ctx, id, app); !errors.Is(err, api.ErrSecretUnavailable) {
			t.Fatal("list allowed")
		}
		if _, err := f.ApplicationHTTP(ctx, id, app, query); !errors.Is(err, api.ErrSecretUnavailable) {
			t.Fatal("HTTP allowed")
		}
		if _, err := f.ApplicationDial(ctx, id, app, "DB"); !errors.Is(err, api.ErrSecretUnavailable) {
			t.Fatal("stream allowed")
		}
	}
	denied(ctx, string(otherProject), "client")
	denied(ctx, id, "other")
	denied(t.Context(), id, "client")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	denied(cancelled, id, "client")
	f.permissions.denied = true
	denied(ctx, id, "client")
	if len(f.site.requests) != 1 {
		t.Fatal("denied requests reached upstream")
	}
}
