package codex

import (
	"fmt"
	"os"
	"path/filepath"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// accountRun is one chat run on a saved Codex account in a private CODEX_HOME:
// the saved credential, the run's home on the host and in the container, and
// the credential spec that copies its auth.json between them.
type accountRun struct {
	saved         auth.RunCredential
	hostHome      string
	containerHome string
	credentials   provisioning.CredentialSpec
}

// newAccountRun creates the private CODEX_HOME for req's account, project, and
// conversation with mode 0700, writes the saved credential into it as
// auth.json, and links the shared Codex config into it. It returns an error
// when the home cannot be created, secured, or filled.
func newAccountRun(req service.RunRequest, saved auth.RunCredential, paths *hostPaths) (*accountRun, error) {
	nativeConversationID := req.NativeConversationID
	if nativeConversationID == "" {
		nativeConversationID = req.ConversationID
	}
	scope := harnessruntime.AccountHomeScope(saved.AccountID, req.ProjectID, nativeConversationID)
	hostHome := filepath.Join(paths.homeDir(), "run-accounts", scope, ".codex")
	containerHome := filepath.Join(containerCodexDir, "run-accounts", scope, ".codex")
	if err := os.MkdirAll(hostHome, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create isolated Codex account home: %w", err)
	}
	if err := os.Chmod(hostHome, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("secure isolated Codex account home: %w", err)
	}
	if err := replaceCredentialFile(filepath.Join(hostHome, "auth.json"), saved.Credential); err != nil {
		return nil, fmt.Errorf("materialize Codex account: %w", err)
	}
	if err := linkCodexSharedState(hostHome, paths.homeDir()); err != nil {
		return nil, err
	}
	return &accountRun{
		saved: saved, hostHome: hostHome, containerHome: containerHome,
		credentials: provisioning.CredentialSpec{
			Name: "codex-run-account", HostDir: hostHome, ContainerDir: containerHome,
			Files: []provisioning.CredentialFile{{
				HostPath: filepath.Join(hostHome, "auth.json"), ContainerPath: filepath.Join(containerHome, "auth.json"),
				Mode: "600", PushRequired: true, PullRequired: true, HostAuthoritative: true,
			}},
		},
	}, nil
}

// linkCodexSharedState symlinks AGENTS.md, config.toml, and skills from
// sharedHome into runHome, skipping names that sharedHome lacks or runHome
// already has.
func linkCodexSharedState(runHome, sharedHome string) error {
	for _, name := range []string{"AGENTS.md", "config.toml", "skills"} {
		target := filepath.Join(sharedHome, name)
		if _, err := os.Lstat(target); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("inspect shared Codex state %s: %w", name, err)
		}
		link := filepath.Join(runHome, name)
		if _, err := os.Lstat(link); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("inspect isolated Codex state %s: %w", name, err)
		}
		if err := os.Symlink(target, link); err != nil {
			return fmt.Errorf("link shared Codex state %s: %w", name, err)
		}
	}
	return nil
}

// hostCredential reads the run's auth.json from its host home, where a login
// Codex refreshed during the run ends up, after a container sync if needed.
func (r *accountRun) hostCredential() ([]byte, error) {
	return os.ReadFile(filepath.Join(r.hostHome, "auth.json"))
}

// codexAccountContainerArgs returns the sh arguments that run
// codexAccountCommand in a container: link the shared Codex state into runHome,
// then exec binary with args.
func codexAccountContainerArgs(runHome, binary string, args []string) []string {
	wrapped := []string{"-c", codexAccountCommand, "remote-codex-account", runHome, containerCodexDir, binary}
	return append(wrapped, args...)
}
