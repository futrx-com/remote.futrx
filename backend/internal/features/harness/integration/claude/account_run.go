package claude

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

// accountRun is one run's private Claude config directory for a saved
// account: the account's login, the directory's host and container paths,
// and the credential spec that copies its files between them.
type accountRun struct {
	saved         auth.RunCredential
	hostHome      string
	containerHome string
	credentials   provisioning.CredentialSpec
}

// newAccountRun creates, or reuses, the private Claude home for this account,
// project and native conversation under the host's run-accounts directory,
// writes the saved login into it, and links the shared Claude configuration
// into it. It errors when the directory or its files cannot be written.
func newAccountRun(req service.RunRequest, saved auth.RunCredential, host service.HostEnvironment) (*accountRun, error) {
	nativeConversationID := req.NativeConversationID
	if nativeConversationID == "" {
		nativeConversationID = req.ConversationID
	}
	scope := harnessruntime.AccountHomeScope(saved.AccountID, req.ProjectID, nativeConversationID)
	hostHome := filepath.Join(claudeHomeDir(host), "run-accounts", scope)
	containerHome := filepath.Join(containerClaudeHome, "run-accounts", scope)
	if err := os.MkdirAll(hostHome, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create isolated Claude account home: %w", err)
	}
	if err := os.Chmod(hostHome, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("secure isolated Claude account home: %w", err)
	}
	if err := writeAccountCredential(
		replaceCredentialFile,
		filepath.Join(hostHome, ".credentials.json"),
		filepath.Join(hostHome, ".claude.json"),
		saved.Credential,
	); err != nil {
		return nil, fmt.Errorf("materialize Claude account: %w", err)
	}
	if err := linkClaudeSharedState(hostHome, claudeHomeDir(host)); err != nil {
		return nil, err
	}
	return &accountRun{
		saved: saved, hostHome: hostHome, containerHome: containerHome,
		credentials: provisioning.CredentialSpec{
			Name: "claude-run-account", HostDir: hostHome, ContainerDir: containerHome,
			Files: []provisioning.CredentialFile{
				{
					HostPath: filepath.Join(hostHome, ".claude.json"), ContainerPath: filepath.Join(containerHome, ".claude.json"),
					Mode: "600", PushRequired: true, PullRequired: true, HostAuthoritative: true,
				},
				{
					HostPath: filepath.Join(hostHome, ".credentials.json"), ContainerPath: filepath.Join(containerHome, ".credentials.json"),
					Mode: "600", PushRequired: true, PullRequired: true, HostAuthoritative: true,
				},
			},
		},
	}, nil
}

// linkClaudeSharedState symlinks the shared Claude configuration (CLAUDE.md,
// settings, commands, skills and plugins) from sharedHome into runHome, so an
// isolated account run keeps the user's setup. Entries missing from
// sharedHome or already present in runHome are skipped.
func linkClaudeSharedState(runHome, sharedHome string) error {
	for _, name := range []string{"CLAUDE.md", "settings.json", "settings.local.json", "commands", "skills", "plugins"} {
		target := filepath.Join(sharedHome, name)
		if _, err := os.Lstat(target); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("inspect shared Claude state %s: %w", name, err)
		}
		link := filepath.Join(runHome, name)
		if _, err := os.Lstat(link); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("inspect isolated Claude state %s: %w", name, err)
		}
		if err := os.Symlink(target, link); err != nil {
			return fmt.Errorf("link shared Claude state %s: %w", name, err)
		}
	}
	return nil
}

// hostCredential reads the account login from the run's host-side home,
// including any token refresh the CLI saved during the run.
func (r *accountRun) hostCredential() ([]byte, error) {
	return readAccountCredential(
		filepath.Join(r.hostHome, ".credentials.json"),
		filepath.Join(r.hostHome, ".claude.json"),
	)
}

// claudeAccountContainerArgs returns sh arguments that, inside a project
// container, link the container's shared Claude configuration into runHome
// (see claudeAccountCommand) and then exec binary with args.
func claudeAccountContainerArgs(runHome, binary string, args []string) []string {
	wrapped := []string{"-c", claudeAccountCommand, "remote-claude-account", runHome, containerClaudeHome, binary}
	return append(wrapped, args...)
}
