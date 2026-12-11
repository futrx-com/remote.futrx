package tests

import (
	"context"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestCodexNativeForkAndResumeRetainSourceAccountHome(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	codexInstallFakeContainerAppServer(t)
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "account",
		Accounts: []auth.AccountRecord{
			{ID: "account", Label: "Account", Credential: codexTestCredential("account", "test")},
			{ID: "other", Label: "Other", Credential: codexTestCredential("other", "test")},
		},
	}}
	project := service.Project{ID: "project", ContainerName: "account-project", Status: service.ProjectStatusRunning}
	credentials := &codexFakeCodexCredentials{}
	provider := codexBuildRuntime(t, codexRuntimeOptions{
		store: store, projects: codexFakeCodexProjects{project: project}, containers: codexContainerDependencies(credentials),
	}).provider

	source := codexRunAccountHome(t, provider, credentials, service.RunRequest{
		AccountID: "account", ConversationID: "source-chat", ProjectID: "project", Prompt: "hello",
	})
	for _, fork := range []bool{true, false} {
		run := codexRunAccountHome(t, provider, credentials, service.RunRequest{
			AccountID: "account", ConversationID: "fork-chat", NativeConversationID: "source-chat", ProjectID: "project", Fork: fork,
			Prompt: "hello",
		})
		if run.HostDir != source.HostDir || run.ContainerDir != source.ContainerDir {
			t.Fatalf("native %t home = %q / %q, source home = %q / %q", fork, run.HostDir, run.ContainerDir, source.HostDir, source.ContainerDir)
		}
	}
	other := codexRunAccountHome(t, provider, credentials, service.RunRequest{
		AccountID: "other", ConversationID: "fork-chat", NativeConversationID: "source-chat", ProjectID: "project", Prompt: "hello",
	})
	if other.HostDir == source.HostDir || other.ContainerDir == source.ContainerDir {
		t.Fatal("native source scope crossed account isolation")
	}
}

// codexRunAccountHome runs req, a project run on a saved account, and returns
// the credential spec its project preparation received: the private account
// home on the host (HostDir) and in the container (ContainerDir).
func codexRunAccountHome(
	t *testing.T,
	provider *codex.Provider,
	credentials *codexFakeCodexCredentials,
	req service.RunRequest,
) provisioning.CredentialSpec {
	t.Helper()
	credentials.ensured = provisioning.CredentialSpec{}
	if err := provider.Run(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	if credentials.ensured.HostDir == "" || credentials.ensured.ContainerDir == "" || len(credentials.ensured.Files) == 0 {
		t.Fatalf("run %q prepared no account home: %#v", req.ConversationID, credentials.ensured)
	}
	return credentials.ensured
}
