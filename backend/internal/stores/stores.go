package stores

import (
	"context"
	"fmt"

	serviceemail "github.com/futrx-com/remote.futrx.com/internal/features/email/service"
	emailstorage "github.com/futrx-com/remote.futrx.com/internal/features/email/storage"
	serviceselfupdate "github.com/futrx-com/remote.futrx.com/internal/features/selfupdate/service"
	selfupdatestorage "github.com/futrx-com/remote.futrx.com/internal/features/selfupdate/storage"
	serviceusage "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	usagestorage "github.com/futrx-com/remote.futrx.com/internal/features/usage/storage"
	serviceusersettings "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	usersettingsstorage "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/storage"
	servicepermission "github.com/futrx-com/remote.futrx.com/internal/rbac"
	serviceapplications "github.com/futrx-com/remote.futrx.com/internal/service/applications"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/service/audit"
	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	harnessquota "github.com/futrx-com/remote.futrx.com/internal/service/harness/quota"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
	servicepush "github.com/futrx-com/remote.futrx.com/internal/service/push"
	serviceshare "github.com/futrx-com/remote.futrx.com/internal/service/share"
	serviceuser "github.com/futrx-com/remote.futrx.com/internal/service/user"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileagentquota"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileapplications"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileapplicationturns"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileaudit"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileauth"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filepermissions"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileproject"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileprojectaccess"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileprojectsecrets"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileprojectshares"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filepush"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filesessions"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filetwofactor"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileusers"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

type AuthStore interface {
	serviceauth.Store
}

// ChatStore exposes conversation persistence at the composition boundary.
type ChatStore interface {
	servicechat.Repository
	servicechat.TranscriptEventSource
	servicechat.TranscriptEventWindowSource
	servicechat.TranscriptReader
}

// PushStore exposes the subscription, account-cleanup, and VAPID capabilities
// required at the application composition boundary.
type PushStore interface {
	servicepush.Repository
	DeleteAll(ctx context.Context, email string) error
	VAPIDKeys(generate func() (private string, public string, err error)) (string, string, error)
}

type Stores struct {
	Audit            serviceaudit.Store
	Chats            ChatStore
	closeChats       func() error
	Projects         serviceproject.Repository
	ProjectSecrets   serviceproject.SecretsRepository
	ProjectAccess    serviceproject.AccessRepository
	Auth             AuthStore
	Users            serviceuser.Repository
	UserSettings     serviceusersettings.Repository
	TwoFactor        serviceauth.TwoFactorStore
	SessionRegistry  serviceauth.SessionRegistryStore
	Applications     serviceapplications.Store
	ApplicationTurns serviceapplications.AgentTurnRepository
	Push             PushStore
	Usage            serviceusage.Repository
	SelfUpdate       serviceselfupdate.RunStore
	HarnessAPIKeys   harnessauth.APIKeyStore
	Email            serviceemail.ConfigurationStore
	HarnessQuota     harnessquota.Repository
	HarnessAccounts  harnessauth.AccountStore
	ProjectShares    serviceshare.Repository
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
	chats, err := sqlitechat.New(dataDir)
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

	projects, err := fileproject.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init project store: %w", err)
	}

	projectSecrets, err := fileprojectsecrets.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init project secrets store: %w", err)
	}

	projectAccess, err := fileprojectaccess.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init project access store: %w", err)
	}

	projectShares, err := fileprojectshares.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init project shares store: %w", err)
	}

	users, err := fileusers.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init users store: %w", err)
	}

	userSettings, err := usersettingsstorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init user settings store: %w", err)
	}

	auditLog, err := fileaudit.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init audit store: %w", err)
	}

	twoFactor, err := filetwofactor.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init two-factor store: %w", err)
	}

	sessionRegistry, err := filesessions.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init session registry store: %w", err)
	}

	usage, err := usagestorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init usage store: %w", err)
	}
	applications, err := fileapplications.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init applications store: %w", err)
	}

	permissions, err := filepermissions.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init permissions store: %w", err)
	}

	harnessQuota, err := fileagentquota.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init agent quota store: %w", err)
	}

	push, err := filepush.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init push subscriptions store: %w", err)
	}

	authStore := fileauth.New(dataDir)
	email := emailstorage.New(dataDir)
	ready = true
	return Stores{
		Audit:            auditLog,
		Chats:            chats,
		closeChats:       chats.Close,
		Projects:         projects,
		ProjectSecrets:   projectSecrets,
		ProjectAccess:    projectAccess,
		Auth:             authStore,
		Users:            users,
		UserSettings:     userSettings,
		TwoFactor:        twoFactor,
		SessionRegistry:  sessionRegistry,
		Applications:     applications,
		ApplicationTurns: fileapplicationturns.New(dataDir),
		Push:             push,
		Usage:            usage,
		SelfUpdate:       selfupdatestorage.New(dataDir),
		HarnessAPIKeys:   authStore,
		Email:            email,
		HarnessQuota:     harnessQuota,
		HarnessAccounts:  authStore,
		ProjectShares:    projectShares,
		Permissions:      permissions,
	}, nil
}
