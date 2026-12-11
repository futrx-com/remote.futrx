package mcp

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// secretKey names one stored secret.
type secretKey struct {
	owner   Owner
	server  string
	setting string
}

// memory is an in-memory Repository and SecretStore.
type memory struct {
	servers map[Owner][]Server
	secrets map[secretKey]string
}

// Servers returns owner's servers.
func (m *memory) Servers(_ context.Context, owner Owner) ([]Server, error) {
	return m.servers[owner], nil
}

// SaveServers replaces owner's servers.
func (m *memory) SaveServers(_ context.Context, owner Owner, servers []Server) error {
	m.servers[owner] = servers
	return nil
}

// Secret returns a stored secret.
func (m *memory) Secret(_ context.Context, owner Owner, server, setting string) (string, bool, error) {
	value, ok := m.secrets[secretKey{owner, server, setting}]
	return value, ok, nil
}

// SetSecret stores a secret.
func (m *memory) SetSecret(_ context.Context, owner Owner, server, setting, value string) error {
	m.secrets[secretKey{owner, server, setting}] = value
	return nil
}

// DeleteSecrets removes a server's secrets.
func (m *memory) DeleteSecrets(_ context.Context, owner Owner, server string) error {
	for key := range m.secrets {
		if key.owner == owner && key.server == server {
			delete(m.secrets, key)
		}
	}
	return nil
}

// newMemory returns an empty store.
func newMemory() *memory {
	return &memory{servers: map[Owner][]Server{}, secrets: map[secretKey]string{}}
}

// TestForRunNamesSecretVariables checks that a run gets its servers with
// each secret behind a fresh variable, the project's server replacing the
// user's of the same name, and servers over an unsupported transport left
// out.
func TestForRunNamesSecretVariables(t *testing.T) {
	store := newMemory()
	service := New(store, store)
	ctx := context.Background()
	user, project := Owner{Kind: OwnerUser, ID: "ana"}, Owner{Kind: OwnerProject, ID: "p1"}

	github := Server{
		Name: "github", Transport: adapter.MCPStdio, Command: "npx", Args: []string{"-y", "github-mcp"},
		Env: []Setting{{Name: "GITHUB_TOKEN", Value: "ghp_secret", Secret: true}, {Name: "LOG_LEVEL", Value: "warn"}},
	}
	if err := service.Save(ctx, user, github, map[string]string{"GITHUB_TOKEN": "ghp_user"}); err != nil {
		t.Fatalf("Save(user github) = %v", err)
	}
	if stored := store.servers[user][0].Env[0]; stored.Value != "" || !stored.Secret {
		t.Fatalf("the secret reached the repository: %+v", stored)
	}
	projectGithub := github
	projectGithub.Env = []Setting{{Name: "GITHUB_TOKEN", Secret: true}}
	if err := service.Save(ctx, project, projectGithub, map[string]string{"GITHUB_TOKEN": "ghp_project"}); err != nil {
		t.Fatalf("Save(project github) = %v", err)
	}
	docs := Server{Name: "docs", Transport: adapter.MCPHTTP, URL: "https://docs.example/mcp",
		Headers: []Setting{{Name: "Authorization", Secret: true}}}
	if err := service.Save(ctx, user, docs, map[string]string{"Authorization": "Bearer abc"}); err != nil {
		t.Fatalf("Save(docs) = %v", err)
	}

	servers, environment, err := service.ForRun(ctx, []Owner{user, project}, []adapter.MCPTransport{adapter.MCPStdio})
	if err != nil {
		t.Fatalf("ForRun() = %v", err)
	}
	if len(servers) != 1 || servers[0].Name != "github" {
		t.Fatalf("servers = %+v, want only github over stdio", servers)
	}
	if got := servers[0].Env; len(got) != 1 || got[0].FromEnv != "REMOTE_MCP_GITHUB_GITHUB_TOKEN" || got[0].Value != "" {
		t.Fatalf("github env = %+v, want the project's secret by variable", got)
	}
	if environment["REMOTE_MCP_GITHUB_GITHUB_TOKEN"] != "ghp_project" || len(environment) != 1 {
		t.Fatalf("environment = %v", environment)
	}

	both, environment, err := service.ForRun(ctx, []Owner{user}, []adapter.MCPTransport{adapter.MCPStdio, adapter.MCPHTTP})
	if err != nil || len(both) != 2 || environment["REMOTE_MCP_DOCS_AUTHORIZATION"] != "Bearer abc" {
		t.Fatalf("ForRun(user, both) = %+v, %v, %v", both, environment, err)
	}
}

// TestSaveAndRemoveCheckServers checks that a malformed server is refused,
// a secret never stored fails the run, and removing deletes the secrets.
func TestSaveAndRemoveCheckServers(t *testing.T) {
	store := newMemory()
	service := New(store, store)
	ctx := context.Background()
	owner := Owner{Kind: OwnerProject, ID: "p1"}
	if err := service.Save(ctx, owner, Server{Name: "bad name", Transport: adapter.MCPStdio, Command: "x"}, nil); !errors.Is(err, adapter.ErrInvalidMCPServer) {
		t.Fatalf("Save(bad name) = %v, want ErrInvalidMCPServer", err)
	}
	server := Server{Name: "db", Transport: adapter.MCPStdio, Command: "db-mcp", Env: []Setting{{Name: "DB_PASSWORD", Secret: true}}}
	if err := service.Save(ctx, owner, server, nil); err != nil {
		t.Fatalf("Save() = %v", err)
	}
	if _, _, err := service.ForRun(ctx, []Owner{owner}, []adapter.MCPTransport{adapter.MCPStdio}); !errors.Is(err, ErrMissingSecret) {
		t.Fatalf("ForRun() without the secret = %v, want ErrMissingSecret", err)
	}
	if err := service.Save(ctx, owner, server, map[string]string{"DB_PASSWORD": "pw"}); err != nil {
		t.Fatal(err)
	}
	if err := service.Remove(ctx, owner, "db"); err != nil {
		t.Fatalf("Remove() = %v", err)
	}
	if len(store.servers[owner]) != 0 || len(store.secrets) != 0 {
		t.Fatalf("after Remove: servers %v, secrets %v", store.servers[owner], store.secrets)
	}
	if err := service.Remove(ctx, owner, "db"); !errors.Is(err, ErrUnknownServer) {
		t.Fatalf("Remove(again) = %v, want ErrUnknownServer", err)
	}
}

// TestVariableNamesStayUnique checks that two settings cleaning to the same
// name get different variables.
func TestVariableNamesStayUnique(t *testing.T) {
	names := variableNames{}
	first, second := names.next("a-b", "token"), names.next("a_b", "token")
	if first != "REMOTE_MCP_A_B_TOKEN" || second != "REMOTE_MCP_A_B_TOKEN_2" {
		t.Fatalf("names = %q, %q", first, second)
	}
}
