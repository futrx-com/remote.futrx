package tests

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
)

// protectedSecrets grants every run the same variables.
type protectedSecrets struct {
	variables map[string]string
	err       error
	project   project.ID
	email     string
	calls     int
	revoked   int
}

func (p *protectedSecrets) GrantRun(_ context.Context, id project.ID, email string) (map[string]string, func(), error) {
	p.project, p.email = id, email
	p.calls++
	if p.err != nil || p.variables == nil {
		return nil, nil, p.err
	}
	return p.variables, func() { p.revoked++ }, nil
}

func TestARunGetsItsProjectsProtectedSecrets(t *testing.T) {
	variables := map[string]string{"TOKEN": "placeholder", "TOKEN_URL": "https://remote.test/vault-gateway/grant/TOKEN"}
	for name, tc := range map[string]struct {
		projectID chat.ProjectID
		secrets   *protectedSecrets
		want      map[string]string
		calls     int
		fails     bool
	}{
		"granted":         {"aaaa1111", &protectedSecrets{variables: variables}, variables, 1, false},
		"none":            {"aaaa1111", &protectedSecrets{}, nil, 1, false},
		"outside project": {"", &protectedSecrets{variables: variables}, nil, 0, false},
		"unreadable":      {"aaaa1111", &protectedSecrets{err: errors.New("disk error")}, nil, 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			store := newMemoryChats()
			meta, err := store.Create(context.Background(), chat.Meta{ID: "aabbcc77", Provider: chat.ProviderCodex, ProjectID: tc.projectID, Cwd: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			provider := &applicationPromptProvider{}
			registry := harnessservice.NewRegistry()
			if err := registry.Register(provider); err != nil {
				t.Fatal(err)
			}
			svc := service.New(store, nil, service.NewHub(store), registry, service.WithHarnessPolicy(codexTestHarnessPolicy()))
			svc.SetProtectedSecrets(tc.secrets)
			handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "hello", Actor: service.Actor{Email: "owner@example.com"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			result := awaitScheduleRun(t, handle)
			if (result.Err != nil) != tc.fails || tc.secrets.calls != tc.calls {
				t.Fatalf("result = %v, asked %d times", result.Err, tc.secrets.calls)
			}
			if tc.fails {
				return
			}
			// They are kept apart from what Remote issues to the run itself,
			// which a project may not change.
			request := provider.request(t, 0)
			if !maps.Equal(request.SecretEnv, tc.want) || len(request.RuntimeEnv) != 0 {
				t.Fatalf("secret variables = %v, runtime variables = %v", request.SecretEnv, request.RuntimeEnv)
			}
			if tc.want != nil && (tc.secrets.revoked != 1 || tc.secrets.email != "owner@example.com" || tc.secrets.project != "aaaa1111") {
				t.Fatalf("grant = %+v", tc.secrets)
			}
		})
	}
}
