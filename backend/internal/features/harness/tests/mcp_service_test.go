package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/mcp"
)

// mcpSecretKey names one stored secret.
type mcpSecretKey struct {
	owner   mcp.Owner
	server  string
	setting string
}

// mcpMemory is an in-memory mcp.Repository and mcp.SecretStore.
type mcpMemory struct {
	servers map[mcp.Owner][]mcp.Server
	secrets map[mcpSecretKey]string
}

// Servers returns owner's servers.
func (m *mcpMemory) Servers(_ context.Context, owner mcp.Owner) ([]mcp.Server, error) {
	return m.servers[owner], nil
}

// SaveServers replaces owner's servers.
func (m *mcpMemory) SaveServers(_ context.Context, owner mcp.Owner, servers []mcp.Server) error {
	m.servers[owner] = servers
	return nil
}

// Secret returns a stored secret.
func (m *mcpMemory) Secret(_ context.Context, owner mcp.Owner, server, setting string) (string, bool, error) {
	value, ok := m.secrets[mcpSecretKey{owner, server, setting}]
	return value, ok, nil
}

// SetSecret stores a secret.
func (m *mcpMemory) SetSecret(_ context.Context, owner mcp.Owner, server, setting, value string) error {
	m.secrets[mcpSecretKey{owner, server, setting}] = value
	return nil
}

// DeleteSecrets removes a server's secrets.
func (m *mcpMemory) DeleteSecrets(_ context.Context, owner mcp.Owner, server string) error {
	for key := range m.secrets {
		if key.owner == owner && key.server == server {
			delete(m.secrets, key)
		}
	}
	return nil
}

// mcpNewMemory returns an empty store.
func mcpNewMemory() *mcpMemory {
	return &mcpMemory{servers: map[mcp.Owner][]mcp.Server{}, secrets: map[mcpSecretKey]string{}}
}

// TestMcpForRunNamesSecretVariables checks that a run gets its servers with
// each secret behind a fresh variable, the project's server replacing the
// user's of the same name, and servers over an unsupported transport left
// out.
func TestMcpForRunNamesSecretVariables(t *testing.T) {
	store := mcpNewMemory()
	service := mcp.New(store, store)
	ctx := context.Background()
	user, project := mcp.Owner{Kind: mcp.OwnerUser, ID: "ana"}, mcp.Owner{Kind: mcp.OwnerProject, ID: "p1"}

	github := mcp.Server{
		Name: "github", Transport: adapter.MCPStdio, Command: "npx", Args: []string{"-y", "github-mcp"},
		Env: []mcp.Setting{{Name: "GITHUB_TOKEN", Value: "ghp_secret", Secret: true}, {Name: "LOG_LEVEL", Value: "warn"}},
	}
	if err := service.Save(ctx, user, github, map[string]string{"GITHUB_TOKEN": "ghp_user"}); err != nil {
		t.Fatalf("Save(user github) = %v", err)
	}
	if stored := store.servers[user][0].Env[0]; stored.Value != "" || !stored.Secret {
		t.Fatalf("the secret reached the repository: %+v", stored)
	}
	projectGithub := github
	projectGithub.Env = []mcp.Setting{{Name: "GITHUB_TOKEN", Secret: true}}
	if err := service.Save(ctx, project, projectGithub, map[string]string{"GITHUB_TOKEN": "ghp_project"}); err != nil {
		t.Fatalf("Save(project github) = %v", err)
	}
	docs := mcp.Server{Name: "docs", Transport: adapter.MCPHTTP, URL: "https://docs.example/mcp",
		Headers: []mcp.Setting{{Name: "Authorization", Secret: true}}}
	if err := service.Save(ctx, user, docs, map[string]string{"Authorization": "Bearer abc"}); err != nil {
		t.Fatalf("Save(docs) = %v", err)
	}

	servers, environment, err := service.ForRun(ctx, []mcp.Owner{user, project}, []adapter.MCPTransport{adapter.MCPStdio})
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

	both, environment, err := service.ForRun(ctx, []mcp.Owner{user}, []adapter.MCPTransport{adapter.MCPStdio, adapter.MCPHTTP})
	if err != nil || len(both) != 2 || environment["REMOTE_MCP_DOCS_AUTHORIZATION"] != "Bearer abc" {
		t.Fatalf("ForRun(user, both) = %+v, %v, %v", both, environment, err)
	}
}

// TestMcpSaveAndRemoveCheckServers checks that a malformed server is refused,
// a secret never stored fails the run, and removing deletes the secrets.
func TestMcpSaveAndRemoveCheckServers(t *testing.T) {
	store := mcpNewMemory()
	service := mcp.New(store, store)
	ctx := context.Background()
	owner := mcp.Owner{Kind: mcp.OwnerProject, ID: "p1"}
	if err := service.Save(ctx, owner, mcp.Server{Name: "bad name", Transport: adapter.MCPStdio, Command: "x"}, nil); !errors.Is(err, adapter.ErrInvalidMCPServer) {
		t.Fatalf("Save(bad name) = %v, want ErrInvalidMCPServer", err)
	}
	server := mcp.Server{Name: "db", Transport: adapter.MCPStdio, Command: "db-mcp", Env: []mcp.Setting{{Name: "DB_PASSWORD", Secret: true}}}
	if err := service.Save(ctx, owner, server, nil); err != nil {
		t.Fatalf("Save() = %v", err)
	}
	if _, _, err := service.ForRun(ctx, []mcp.Owner{owner}, []adapter.MCPTransport{adapter.MCPStdio}); !errors.Is(err, mcp.ErrMissingSecret) {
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
	if err := service.Remove(ctx, owner, "db"); !errors.Is(err, mcp.ErrUnknownServer) {
		t.Fatalf("Remove(again) = %v, want ErrUnknownServer", err)
	}
}

// TestMcpVariableNamesStayUnique checks, through ForRun, that two settings
// cleaning to the same name get different variables: servers "a-b" and "a_b"
// each have a secret "token", which both clean to REMOTE_MCP_A_B_TOKEN.
func TestMcpVariableNamesStayUnique(t *testing.T) {
	store := mcpNewMemory()
	service := mcp.New(store, store)
	ctx := context.Background()
	owner := mcp.Owner{Kind: mcp.OwnerProject, ID: "p1"}
	for _, name := range []string{"a-b", "a_b"} {
		server := mcp.Server{Name: name, Transport: adapter.MCPStdio, Command: "mcp", Env: []mcp.Setting{{Name: "token", Secret: true}}}
		if err := service.Save(ctx, owner, server, map[string]string{"token": "secret-" + name}); err != nil {
			t.Fatalf("Save(%s) = %v", name, err)
		}
	}
	servers, environment, err := service.ForRun(ctx, []mcp.Owner{owner}, []adapter.MCPTransport{adapter.MCPStdio})
	if err != nil {
		t.Fatalf("ForRun() = %v", err)
	}
	if len(servers) != 2 || len(servers[0].Env) != 1 || len(servers[1].Env) != 1 {
		t.Fatalf("servers = %+v, want a-b and a_b with one setting each", servers)
	}
	first, second := servers[0].Env[0].FromEnv, servers[1].Env[0].FromEnv
	if first != "REMOTE_MCP_A_B_TOKEN" || second != "REMOTE_MCP_A_B_TOKEN_2" {
		t.Fatalf("names = %q, %q", first, second)
	}
	if environment[first] != "secret-a-b" || environment[second] != "secret-a_b" {
		t.Fatalf("environment = %v", environment)
	}
}
