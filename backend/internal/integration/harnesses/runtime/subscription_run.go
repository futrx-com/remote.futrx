package runtime

import (
	"context"
	"log"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

// AccountHome is the provider-specific credential layout for an isolated run.
type AccountHome struct {
	HostHome       string
	ContainerHome  string
	Credentials    provisioning.CredentialSpec
	ReadCredential func() ([]byte, error)
}

// SubscriptionRun holds the account lease through execution and credential capture.
type SubscriptionRun struct {
	Provider          harness.ProviderID
	Accounts          *harnessauth.AccountService
	Collector         provisioning.CredentialCollector
	SyncTimeout       time.Duration
	Profile           provisioning.Profile
	ValidateHostLogin func(provisioning.Profile) error
}

func (s SubscriptionRun) Run(ctx context.Context, req harness.RunRequest, emit func(harness.Event),
	materialize func(harness.RunRequest, harnessauth.RunCredential) (*AccountHome, error),
	execute func(context.Context, harness.RunRequest, func(harness.Event), *AccountHome) (string, error),
) error {
	if emit == nil {
		emit = func(harness.Event) {}
	}
	if req.Provider == "" {
		req.Provider = s.Provider
	}
	var home *AccountHome
	var saved harnessauth.RunCredential
	if s.Accounts != nil {
		var isolated bool
		var err error
		saved, isolated, err = s.Accounts.CredentialForRun(ctx, req.AccountID)
		if err != nil {
			return err
		}
		if isolated {
			home, err = materialize(req, saved)
			if err != nil {
				return err
			}
			defer s.Accounts.BeginIsolatedRun(saved.AccountID)()
			emit = EmitForAccount(emit, saved.AccountID)
		} else {
			release, err := s.Accounts.BeginRunFor(ctx, req.AccountID)
			if err != nil {
				return err
			}
			defer release()
		}
	}
	container, err := execute(ctx, req, emit, home)
	if err != nil {
		return err
	}
	s.reconcile(req.ConversationID, container, home, saved)
	return nil
}

func (s SubscriptionRun) reconcile(chatID, container string, home *AccountHome, saved harnessauth.RunCredential) {
	if container != "" {
		if s.Collector == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), s.SyncTimeout)
		spec := s.Profile.Credentials
		scope := ""
		if home != nil {
			spec = home.Credentials
			scope = "isolated "
		}
		err := s.Collector.SyncFromContainer(ctx, container, spec)
		if err == nil && home == nil && s.ValidateHostLogin != nil {
			err = s.ValidateHostLogin(s.Profile)
		}
		cancel()
		if err != nil {
			log.Printf("%s[%s] sync %sauth from %s: %v", s.Provider, chatID, scope, container, err)
		}
		// Even a partial copy can refresh a host file. Let the account service
		// validate its contents before changing the vault.
	}
	if s.Accounts == nil {
		return
	}
	if home == nil {
		ctx, cancel := context.WithTimeout(context.Background(), s.SyncTimeout)
		defer cancel()
		if err := s.Accounts.CaptureAfterRun(ctx); err != nil {
			log.Printf("%s[%s] keep account login after run: %v", s.Provider, chatID, err)
		}
		return
	}
	credential, err := home.ReadCredential()
	if err != nil {
		log.Printf("%s[%s] read isolated account login: %v", s.Provider, chatID, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), s.SyncTimeout)
	defer cancel()
	if err := s.Accounts.CaptureRunCredential(ctx, saved, credential); err != nil {
		log.Printf("%s[%s] keep isolated account login after run: %v", s.Provider, chatID, err)
	}
}
