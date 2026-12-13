package tests

// Fakes shared by the tests of harnesses that run Claude Code or Codex
// against another vendor's models: an API key store, a saved-account store,
// a recording authorizer, a project with a running container, container
// ports that record the runtime assets they publish, the host environment,
// and a fake lxc whose Codex app server answers a turn.

import (
	"context"
	"os"
	"slices"
	"sync"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// pairedFakeAppServer is an lxc that records its arguments in @DIR@/args and plays
// the Codex app server, logging each line it receives to @DIR@/requests.jsonl.
// It opens thread "thread-1" and completes the turn at once, or, when
// @DIR@/hold exists, leaves the turn running until it is interrupted. It has
// no source session to fork.
const pairedFakeAppServer = `#!/bin/sh
dir='@DIR@'
printf '%s\n' "$@" > "$dir/args"
while IFS= read -r line; do
  printf '%s\n' "$line" >> "$dir/requests.jsonl"
  case "$line" in
    *'"method":"initialize"'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"method":"thread/start"'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"the vendor"}}' ;;
    *'"method":"thread/fork"'*) printf '%s\n' '{"id":2,"error":{"code":-1,"message":"thread not found"}}' ;;
    *'"method":"turn/start"'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress"}}}'
      if [ -f "$dir/hold" ]; then
        printf '%s\n' '{"method":"turn/started","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"inProgress"}}}'
      else
        printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed"}}}'
      fi
      ;;
    *'"method":"turn/interrupt"'*)
      sleep 0.3
      printf '%s\n' '{"id":4,"result":{}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"interrupted"}}}'
      ;;
  esac
done
`

// pairedKeyStore is an in-memory API key store holding one key.
type pairedKeyStore struct {
	mu  sync.Mutex
	key string
}

// pairedAccountStore is an in-memory saved-account store holding one
// provider's account set.
type pairedAccountStore struct {
	mu  sync.Mutex
	set auth.AccountSet
}

// pairedAuthorizer records every permission check and denies a check when
// deny, if set, says so; otherwise it allows everything.
type pairedAuthorizer struct {
	mu     sync.Mutex
	checks []rbac.Check
	deny   func(index int, check rbac.Check) bool
}

// pairedProjects resolves every project to a running "project-container"
// with secrets.
type pairedProjects struct {
	secrets []service.ProjectSecret
}

// pairedRuntimeAssets records each set of runtime assets published.
type pairedRuntimeAssets struct {
	mu        sync.Mutex
	published []pairedPublishedAssets
}

// pairedPublishedAssets is one call to publish runtime assets.
type pairedPublishedAssets struct {
	container string
	assets    []provisioning.RuntimeAsset
}

// pairedContainerPorts accepts every CLI, credential, workspace, and
// lifecycle preparation.
type pairedContainerPorts struct{}

// pairedCLIPort accepts every CLI installation.
type pairedCLIPort struct{}

// pairedCredentialPort accepts every credential seeding and collection.
type pairedCredentialPort struct{}

// HarnessAPIKey returns the stored key.
func (s *pairedKeyStore) HarnessAPIKey(context.Context, service.ProviderID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.key, nil
}

// SaveHarnessAPIKey stores key.
func (s *pairedKeyStore) SaveHarnessAPIKey(_ context.Context, _ service.ProviderID, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.key = key
	return nil
}

// DeleteHarnessAPIKey forgets the stored key.
func (s *pairedKeyStore) DeleteHarnessAPIKey(context.Context, service.ProviderID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.key = ""
	return nil
}

// HarnessAccounts returns a copy of the stored account set.
func (s *pairedAccountStore) HarnessAccounts(context.Context, service.ProviderID) (auth.AccountSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.set.Clone(), nil
}

// SaveHarnessAccounts stores set.
func (s *pairedAccountStore) SaveHarnessAccounts(_ context.Context, _ service.ProviderID, set auth.AccountSet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.set = set.Clone()
	return nil
}

// Require records check and allows it unless deny rejects it.
func (a *pairedAuthorizer) Require(_ context.Context, check rbac.Check) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checks = append(a.checks, check)
	if a.deny != nil && a.deny(len(a.checks)-1, check) {
		return rbac.ErrDenied
	}
	return nil
}

// Get returns project id with a running "project-container".
func (p *pairedProjects) Get(_ context.Context, id service.ProjectID) (service.Project, error) {
	return service.Project{ID: id, ContainerName: "project-container", Status: service.ProjectStatusRunning}, nil
}

// Start returns project id, already running.
func (p *pairedProjects) Start(ctx context.Context, id service.ProjectID) (service.Project, error) {
	return p.Get(ctx, id)
}

// ListSecrets returns the project's secrets.
func (p *pairedProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return p.secrets, nil
}

// Ensure records assets as published in container.
func (r *pairedRuntimeAssets) Ensure(_ context.Context, container string, assets []provisioning.RuntimeAsset) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.published = append(r.published, pairedPublishedAssets{container: container, assets: slices.Clone(assets)})
	return nil
}

// EnsureSkillLinks accepts the workspace skill links.
func (pairedContainerPorts) EnsureSkillLinks(context.Context, string) error { return nil }

// EnsureBootAutostart accepts the container's boot autostart.
func (pairedContainerPorts) EnsureBootAutostart(context.Context, string) error { return nil }

// Ensure accepts the CLI installation.
func (pairedCLIPort) Ensure(context.Context, string, provisioning.CLISpec) error { return nil }

// Ensure accepts the credential seeding.
func (pairedCredentialPort) Ensure(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

// SyncFromContainer accepts the credential collection.
func (pairedCredentialPort) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

// pairedTestHost reads the host environment the way internal/config does at
// startup, so t.Setenv in a test reaches the code under test.
func pairedTestHost() service.HostEnvironment {
	return service.HostEnvironment{
		Home:            os.Getenv("HOME"),
		ClaudeConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
		CodexHome:       os.Getenv("CODEX_HOME"),
		KimiCodeHome:    os.Getenv("KIMI_CODE_HOME"),
		Environ:         os.Environ,
	}
}
