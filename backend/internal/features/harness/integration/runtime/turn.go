package runtime

import (
	"context"
	"encoding/json"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"log"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// TurnSpec is how one CLI's turns run. RunTurn does the steps every CLI
// shares; the spec supplies who may run, the CLI's own preparation and
// execution, and where a refreshed login goes afterwards.
type TurnSpec struct {
	// Provider is the CLI's ID; RunTurn sets it on requests that lack one.
	Provider service.ProviderID
	// Access decides who may run and which account the run uses.
	Access Access
	// Prepare adapts the request to what the CLI supports and prepares the
	// run: the isolated account home when Turn.Account is set, and the host or
	// project-container target. It sets Turn.Target and Turn.Binary and, with
	// an account, Turn.AccountHome.
	Prepare func(ctx context.Context, turn *Turn) error
	// Execute runs the prepared turn and returns its outcome, with native
	// failures already mapped to shared errors such as ErrSessionNotFound.
	Execute func(ctx context.Context, turn *Turn) error
	// WriteBack copies a login the run refreshed back to the host and the
	// saved account. Nil for a CLI whose runs refresh no login.
	WriteBack *CredentialWriteBack
}

// Turn is one run of a CLI as RunTurn drives it.
type Turn struct {
	// Request is the run request, as Access and Prepare adjusted it.
	Request service.RunRequest
	// Emit reports the run's events, tagged with the run's account.
	Emit func(service.Event)
	// Account is the saved account the run uses in its own isolated CLI
	// home, or nil on the default login.
	Account *auth.RunCredential
	// APIKey is the key the run uses, for a CLI that signs in with one.
	APIKey string
	// Target is where the CLI runs, on the host or in a project container,
	// with its directory and environment. Prepare sets it.
	Target Target
	// Binary is the CLI command Execute runs in Target. Prepare sets it.
	Binary string
	// AccountHome is Account's isolated CLI home. Prepare sets it whenever
	// Account is set.
	AccountHome *AccountHome
}

// AccountHome is the isolated CLI home a saved account runs in.
type AccountHome struct {
	// HostHome is the home on the host.
	HostHome string
	// ContainerHome is where the home is mounted in a project container.
	ContainerHome string
	// Credentials copies a project run's refreshed login back into HostHome.
	Credentials provisioning.CredentialSpec
	// ReadCredential reads the login the run left in HostHome.
	ReadCredential func() (json.RawMessage, error)
}

// CredentialWriteBack copies a login a successful run refreshed back to where
// Remote keeps it: from a project container to the host, and from the run's
// home to its saved account.
type CredentialWriteBack struct {
	// Collector copies credential files out of a project container.
	Collector provisioning.CredentialCollector
	// Timeout bounds each copy and each save.
	Timeout time.Duration
	// Accounts receives the refreshed login, or nil without saved accounts.
	Accounts *auth.AccountService
	// HostCredentials is what a project run on the default login copies back.
	HostCredentials provisioning.CredentialSpec
	// SyncHost replaces copying HostCredentials, for a CLI whose default login
	// needs more than the spec. Nil copies HostCredentials.
	SyncHost func(ctx context.Context, containerName string) error
}

// RunTurn runs one turn of the CLI spec describes. It grants access and
// reserves the account, lets the CLI prepare the run, checks access again
// (preparation can take long), verifies a resume that requires the account's
// isolated home, runs the CLI, and copies a refreshed login back.
func RunTurn(ctx context.Context, spec TurnSpec, req service.RunRequest, emit func(service.Event)) error {
	if emit == nil {
		emit = func(service.Event) {}
	}
	if req.Provider == "" {
		req.Provider = spec.Provider
	}
	granted, err := spec.Access.acquire(ctx, &req)
	if err != nil {
		return err
	}
	defer granted.release()

	turn := &Turn{
		Request: req,
		Emit:    EmitForAccount(emit, granted.accountID),
		Account: granted.account,
		APIKey:  granted.apiKey,
	}
	if err := spec.Prepare(ctx, turn); err != nil {
		return err
	}
	if err := granted.recheck(ctx); err != nil {
		return err
	}
	if turn.Request.RequireAccountHome {
		if turn.AccountHome == nil {
			return harness.ErrUnverifiedSession
		}
		if err := VerifyAccountSession(ctx, turn.Request.Provider, turn.Request.ResumeID, turn.ContainerName(),
			turn.AccountHome.HostHome, turn.AccountHome.ContainerHome); err != nil {
			return err
		}
	}
	err = spec.Execute(ctx, turn)
	if spec.WriteBack != nil {
		spec.WriteBack.after(turn, err)
	}
	return err
}

// after copies back the login a turn refreshed. Only a successful run counts.
// A run in an isolated account home offers that home's login to its saved
// account; a run on the default login lets the account service capture the
// host login, which a project run first copies back from its container.
func (w *CredentialWriteBack) after(turn *Turn, runErr error) {
	if runErr != nil {
		return
	}
	provider, conversation := turn.Request.Provider, turn.Request.ConversationID
	if turn.Account != nil && turn.AccountHome != nil {
		if turn.ContainerName() != "" {
			if w.Collector == nil {
				return
			}
			w.withTimeout(func(ctx context.Context) {
				if err := w.Collector.SyncFromContainer(ctx, turn.ContainerName(), turn.AccountHome.Credentials); err != nil {
					log.Printf("%s[%s] sync isolated auth from %s: %v", provider, conversation, turn.ContainerName(), err)
				}
			})
		}
		if w.Accounts == nil || turn.AccountHome.ReadCredential == nil {
			return
		}
		credential, err := turn.AccountHome.ReadCredential()
		if err != nil {
			log.Printf("%s[%s] read isolated account login: %v", provider, conversation, err)
			return
		}
		w.withTimeout(func(ctx context.Context) {
			if err := w.Accounts.CaptureRunCredential(ctx, *turn.Account, credential); err != nil {
				log.Printf("%s[%s] keep isolated account login after run: %v", provider, conversation, err)
			}
		})
		return
	}
	if turn.ContainerName() != "" {
		if w.Collector == nil {
			return
		}
		w.withTimeout(func(ctx context.Context) {
			sync := w.SyncHost
			if sync == nil {
				sync = func(ctx context.Context, container string) error {
					return w.Collector.SyncFromContainer(ctx, container, w.HostCredentials)
				}
			}
			// Capture the host login even when the copy failed: the
			// container's login may already have replaced part of it.
			if err := sync(ctx, turn.ContainerName()); err != nil {
				log.Printf("%s[%s] sync auth from %s: %v", provider, conversation, turn.ContainerName(), err)
			}
		})
	}
	// A login copied back from a project container is untrusted: the account
	// service saves it only once it validates as the active account.
	if w.Accounts != nil {
		w.withTimeout(func(ctx context.Context) {
			if err := w.Accounts.CaptureAfterRun(ctx); err != nil {
				log.Printf("%s[%s] keep account login after run: %v", provider, conversation, err)
			}
		})
	}
}

// withTimeout runs do with a fresh context bounded by w.Timeout, so a
// cancelled run still finishes its copy-back.
func (w *CredentialWriteBack) withTimeout(do func(context.Context)) {
	ctx, cancel := context.WithTimeout(context.Background(), w.Timeout)
	defer cancel()
	do(ctx)
}

// ContainerName is the project container the turn runs in, or empty on the
// host.
func (t *Turn) ContainerName() string {
	return t.Target.ContainerName()
}
