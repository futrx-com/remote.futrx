package stores

import (
	"context"
	"fmt"

	servicepermission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	applicationsstorage "github.com/futrx-com/remote.futrx.com/internal/features/applications/storage"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	authstorage "github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	chatstorage "github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"
	serviceemail "github.com/futrx-com/remote.futrx.com/internal/features/email/service"
	emailstorage "github.com/futrx-com/remote.futrx.com/internal/features/email/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
	projectsharestorage "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/storage"
	pushstorage "github.com/futrx-com/remote.futrx.com/internal/features/push/storage"
	serverservice "github.com/futrx-com/remote.futrx.com/internal/features/server/service"
	serverstorage "github.com/futrx-com/remote.futrx.com/internal/features/server/storage"
	serviceusage "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	usagestorage "github.com/futrx-com/remote.futrx.com/internal/features/usage/storage"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	userstorage "github.com/futrx-com/remote.futrx.com/internal/features/user/storage"
	serviceusersettings "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	usersettingsstorage "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/storage"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	harnessquota "github.com/futrx-com/remote.futrx.com/internal/service/harness/quota"

	"github.com/futrx-com/remote.futrx.com/internal/stores/fileagentquota"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileauth"
)

type AuthStore interface {
	authservice.Store
}

// ChatStore exposes conversation persistence at the composition boundary.
type ChatStore interface {
	chatservice.Repository
	chatservice.TranscriptEventSource
	chatservice.TranscriptEventWindowSource
	chatservice.TranscriptReader
}

type Stores struct {
	Audit            serviceaudit.Store
	Chats            ChatStore
	closeChats       func() error
	Projects         projectservice.Repository
	ProjectSecrets   projectservice.SecretsRepository
	ProjectAccess    projectservice.AccessRepository
	Auth             AuthStore
	Users            userservice.Repository
	UserSettings     serviceusersettings.Repository
	TwoFactor        authservice.TwoFactorStore
	SessionRegistry  authservice.SessionRegistryStore
	Applications     applicationsservice.Store
	ApplicationTurns applicationsservice.AgentTurnRepository
	Push             *pushstorage.Store
	Usage            serviceusage.Repository
	SelfUpdate       serverservice.RunStore
	VersionTelemetry serverservice.TelemetryStore
	HarnessAPIKeys   harnessauth.APIKeyStore
	Email            serviceemail.ConfigurationStore
	HarnessQuota     harnessquota.Repository
	HarnessAccounts  harnessauth.AccountStore
	ProjectShares    projectshareservice.Repository
	Permissions      servicepermission.Repository
}

// Close releases the authoritative database and its process lock.
func (stores Stores) Close() error {
	if stores.closeChats != nil {
		return stores.closeChats()
	}
	return nil
}

func New(dataDir string) (Stores, error) {
	chats, err := chatstorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init chat store: %w", err)
	}

	ready := false
	defer func() {
		if !ready {
			_ = chats.Close()
		}
	}()
	if err := chats.EnsureRuntimeReady(context.Background(), dataDir); err != nil {
		return Stores{}, fmt.Errorf("conversation migration required: %w", err)
	}

	projectStores, err := projectstorage.OpenRepositories(dataDir, project.WorkspaceRoot)
	if err != nil {
		return Stores{}, err
	}
	projectShares, err := projectsharestorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init project shares store: %w", err)
	}

	users, err := userstorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init users store: %w", err)
	}

	userSettings, err := usersettingsstorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init user settings store: %w", err)
	}

	auditLog, err := serviceaudit.NewFileStore(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init audit store: %w", err)
	}

	authStore, twoFactor, sessionRegistry, err := NewAuthStores(dataDir)
	if err != nil {
		return Stores{}, err
	}

	usage, err := usagestorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init usage store: %w", err)
	}
	applications, err := applicationsstorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init applications store: %w", err)
	}

	permissions, err := servicepermission.NewFileStore(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init permissions store: %w", err)
	}

	harnessQuota, err := fileagentquota.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init agent quota store: %w", err)
	}

	push, err := pushstorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init push subscriptions store: %w", err)
	}

	harnessCredentials := fileauth.New(dataDir)
	email := emailstorage.New(dataDir)
	ready = true
	return Stores{
		Audit:            auditLog,
		Chats:            chats,
		closeChats:       chats.Close,
		Projects:         projectStores.Projects,
		ProjectSecrets:   projectStores.Secrets,
		ProjectAccess:    projectStores.Access,
		Auth:             authStore,
		Users:            users,
		UserSettings:     userSettings,
		TwoFactor:        twoFactor,
		SessionRegistry:  sessionRegistry,
		Applications:     applications,
		ApplicationTurns: applicationsstorage.NewTurnStore(dataDir),
		Push:             push,
		Usage:            usage,
		SelfUpdate:       serverstorage.New(dataDir),
		VersionTelemetry: serverstorage.NewTelemetryStore(dataDir),
		HarnessAPIKeys:   harnessCredentials,
		Email:            email,
		HarnessQuota:     harnessQuota,
		HarnessAccounts:  harnessCredentials,
		ProjectShares:    projectShares,
		Permissions:      permissions,
	}, nil
}

// NewProjectStores opens only the project's metadata, secret, and membership
// stores, for commands that rebuild project containers without the rest of
// the server's state.
func NewProjectStores(dataDir, workspaceRoot string) (projectstorage.Repositories, error) {
	return projectstorage.OpenRepositories(dataDir, workspaceRoot)
}

// NewApplicationStore opens only the installed-applications store, for
// commands that rebuild project containers without the rest of the server's
// state.
func NewApplicationStore(dataDir string) (applicationsservice.Store, error) {
	store, err := applicationsstorage.New(dataDir)
	if err != nil {
		return nil, err
	}
	return store, nil
}

// NewUserStore opens only the user directory, for commands that read who is
// registered without the rest of the server's state.
func NewUserStore(dataDir string) (userservice.Repository, error) {
	store, err := userstorage.New(dataDir)
	if err != nil {
		return nil, err
	}
	return store, nil
}

// NewAuthStore opens only the auth files, for commands that manage the
// first-boot setup token without the rest of the server's state.
func NewAuthStore(dataDir string) AuthStore {
	return authstorage.New(dataDir)
}

// NewAuthStores opens the auth files in dataDir: the auth store, the
// per-account two-factor enrollments, and the per-account session registry.
func NewAuthStores(dataDir string) (AuthStore, authservice.TwoFactorStore, authservice.SessionRegistryStore, error) {
	twoFactor, err := authstorage.NewTwoFactorStore(dataDir)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("init two-factor store: %w", err)
	}
	sessionRegistry, err := authstorage.NewSessionStore(dataDir)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("init session registry store: %w", err)
	}
	return authstorage.New(dataDir), twoFactor, sessionRegistry, nil
}

// ChatImportProgress is a committed checkpoint of the legacy chat import.
type ChatImportProgress = chatstorage.ImportProgress

// ChatMigrationOptions tunes the legacy chat import.
type ChatMigrationOptions = chatstorage.MigrationOptions

// ChatMigrationResult is what a chat migration did.
type ChatMigrationResult = chatstorage.MigrationResult

// MigrateChats upgrades the conversation database in dataDir and imports the
// legacy JSONL chat files into it, for remote migrate-chats. The backend must
// be stopped.
func MigrateChats(ctx context.Context, dataDir string, options ChatMigrationOptions) (ChatMigrationResult, error) {
	return chatstorage.Migrate(ctx, dataDir, options)
}

// ChatMigrationStatus reports the conversation migration's state in dataDir
// without changing anything, for remote storage-status.
func ChatMigrationStatus(ctx context.Context, dataDir string) (string, error) {
	return chatstorage.MigrationStatus(ctx, dataDir)
}

// ChatSchemaVersion reports the conversation database schema in dataDir, for
// remote storage-schema.
func ChatSchemaVersion(ctx context.Context, dataDir string) (int, error) {
	return chatstorage.SchemaVersion(ctx, dataDir)
}
