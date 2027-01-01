package auth

import (
	"context"
	"strings"
	"sync"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// Flow names how a provider signs in: a managed authorization-code,
// device-code, or API key flow, or an external login that Remote does not
// manage.
type Flow string

// LoginSnapshot is the provider-neutral state shared by managed code and
// device flows. URL is the page the user opens; code flows additionally set
// AwaitingCode and can request a PlanPrompt after the code. Device flows
// may supply UserCode and ExpiresAt.
type LoginSnapshot struct {
	Active       bool             `json:"active"`
	URL          string           `json:"url,omitempty"`
	PlanPrompt   *LoginPlanPrompt `json:"planPrompt,omitempty"`
	AwaitingCode bool             `json:"awaitingCode,omitempty"`
	UserCode     string           `json:"userCode,omitempty"`
	StartedAt    int64            `json:"startedAt,omitempty"`
	ExpiresAt    int64            `json:"expiresAt,omitempty"`
	Completed    bool             `json:"completed,omitempty"`
	Error        string           `json:"error,omitempty"`
}

// Snapshot is the stable auth shape consumed by provider-neutral clients.
// Raw provider status remains available on the legacy routes.
type Snapshot struct {
	ManagedAuthenticated bool              `json:"managedAuthenticated,omitempty"`
	AssignmentRevision   uint64            `json:"assignmentRevision,omitempty"`
	ManagedAccounts      *AccountsSnapshot `json:"managedAccounts,omitempty"`
	Authenticated        bool              `json:"authenticated"`
	Warning              string            `json:"warning,omitempty"`
	Login                LoginSnapshot     `json:"login"`
	Accounts             *AccountsSnapshot `json:"accounts,omitempty"`
}

// Binding is the transport-neutral view of one configured harness auth caller.
// It lets inbound adapters expose HTTP or WebSocket protocols without importing
// a concrete harness package or knowing its CLI policy.
type Binding struct {
	id            service.ProviderID
	flow          Flow
	status        func() any
	subscribe     func() Subscription
	authenticated func() bool
	snapshot      func() Snapshot
	snapshotSub   func() Subscription
	warning       func() string
	accounts      AccountController

	startCode        func(context.Context) (CodeStartResult, error)
	submitCode       func(context.Context, string) error
	submitPlan       func(context.Context, LoginPlanSelection) error
	cancelCode       func(context.Context) error
	isCodeInputError func(error) bool
	startDevice      func(context.Context) (DeviceState, error)
	setAPIKey        func(context.Context, string) error
	setAPIKeyAccount func(context.Context, string, string, string) error
	deleteAPIKey     func(context.Context) error

	audit coreaudit.Recorder
}

// Subscription reads concrete provider status values from their original
// channel while exposing a transport-neutral value to callers.
type Subscription struct {
	next  func(context.Context) (any, bool)
	close func()
}

// NewCodeBinding exposes svc's authorization-code login as provider id's
// binding. A nil svc yields a binding with no status or operations, which is
// not Available.
func NewCodeBinding(id service.ProviderID, svc *CodeService) Binding {
	binding := Binding{id: id, flow: FlowCode}
	if svc == nil {
		return binding
	}
	binding.status = func() any { return svc.Status() }
	binding.subscribe = statusSubscription(svc.Subscribe)
	binding.authenticated = svc.Authenticated
	binding.snapshot = func() Snapshot {
		status := svc.Status()
		return Snapshot{
			Authenticated: status.Authenticated,
			Login: LoginSnapshot{
				Active:       status.Login.Active,
				URL:          status.Login.AuthURL,
				AwaitingCode: status.Login.AwaitingCode,
				PlanPrompt:   status.Login.PlanPrompt,
				StartedAt:    status.Login.StartedAt,
				Completed:    status.Login.Completed,
				Error:        status.Login.Error,
			},
		}
	}
	binding.snapshotSub = binding.subscribe
	binding.startCode = svc.Start
	binding.submitCode = svc.SubmitCode
	binding.submitPlan = svc.SubmitPlan
	binding.cancelCode = svc.Cancel
	binding.isCodeInputError = svc.IsInputError
	return binding
}

// NewDeviceBinding exposes svc's device-code login as provider id's binding. A
// nil svc yields a binding with no status or operations, which is not
// Available.
func NewDeviceBinding[S any](id service.ProviderID, svc *DeviceService[S]) Binding {
	binding := Binding{id: id, flow: FlowDevice}
	if svc == nil {
		return binding
	}
	binding.status = func() any { return svc.Status() }
	binding.subscribe = statusSubscription(svc.Subscribe)
	binding.authenticated = svc.Authenticated
	binding.snapshot = func() Snapshot {
		state := svc.LoginState()
		return Snapshot{
			Authenticated: svc.Authenticated(),
			Login: LoginSnapshot{
				Active:    state.Active,
				URL:       state.VerificationURI,
				UserCode:  state.UserCode,
				StartedAt: state.StartedAt,
				ExpiresAt: state.ExpiresAt,
				Completed: state.Completed,
				Error:     state.Error,
			},
		}
	}
	binding.snapshotSub = binding.subscribe
	binding.startDevice = svc.StartDeviceLogin
	return binding
}

// NewExternalBinding describes authentication that is completed outside
// Remote's managed code/device flows. It intentionally has no status stream
// or mutation callbacks; callers can use the module descriptor to present the
// provider-owned sign-in instructions instead.
func NewExternalBinding(id service.ProviderID) Binding {
	return Binding{
		id: id, flow: FlowExternal,
		snapshot: func() Snapshot { return Snapshot{} },
	}
}

// NewAPIKeyBinding exposes a write-only managed credential flow. Status and
// subscriptions reveal only whether a key exists; the key is never returned.
func NewAPIKeyBinding(id service.ProviderID, svc *APIKeyService) Binding {
	binding := Binding{id: id, flow: FlowAPIKey}
	if svc == nil {
		return binding
	}
	binding.status = func() any { return svc.Status() }
	binding.subscribe = statusSubscription(svc.Subscribe)
	binding.authenticated = svc.Authenticated
	binding.snapshot = func() Snapshot {
		return Snapshot{Authenticated: svc.Authenticated()}
	}
	binding.snapshotSub = binding.subscribe
	binding.setAPIKey = svc.Set
	binding.setAPIKeyAccount = svc.SetAccount
	binding.deleteAPIKey = svc.Delete
	if svc.AccountsEnabled() {
		binding.accounts = svc
	}
	return binding
}

// NewImportBinding uses the write-only key form for a named native login.
// No singleton key or interactive host login exists for these providers.
func NewImportBinding(id service.ProviderID, s *AccountService) Binding {
	b := Binding{id: id, flow: FlowAPIKey}
	if s == nil {
		// Catalog-only builds have no account vault.
		s = &AccountService{}
	} else {
		b.accounts = s
		b.setAPIKeyAccount = s.importAccount
	}
	b.authenticated = func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.importStatusLocked().Authenticated
	}
	b.status = func() any { return APIKeyStatus{Authenticated: b.authenticated()} }
	b.snapshot = func() Snapshot { return Snapshot{Authenticated: b.authenticated()} }
	b.subscribe = statusSubscription(func() (<-chan APIKeyStatus, func()) {
		return s.imports.subscribe(&s.mu, subscriptionBuffer, s.importStatusLocked)
	})
	b.snapshotSub = b.subscribe
	return b
}

// WithWarning adds a live provider-specific diagnostic to the normalized
// snapshot without leaking the provider's raw status shape to clients.
func (b Binding) WithWarning(warning func() string) Binding {
	b.warning = warning
	return b
}

// WithAudit records every code or device login the binding starts, every
// code submitted to it, and every code login it cancels, through recorder.
// Provider credentials are shared by every project on the host, so who
// connected one matters. Cancelling an in-flight login is the closest thing to
// a disconnect and is recorded as one.
func (b Binding) WithAudit(recorder coreaudit.Recorder) Binding {
	b.audit = recorder
	return b
}

// WithAccounts attaches the provider's optional multi-account capability.
func (b Binding) WithAccounts(accounts AccountController) Binding {
	b.accounts = accounts
	return b
}

// ID returns the provider the binding signs in.
func (b Binding) ID() service.ProviderID { return b.id }

// Flow returns the kind of login the binding manages.
func (b Binding) Flow() Flow { return b.flow }

// Available reports whether a managed auth service backs the binding, so its
// raw status can be read and subscribed to. External bindings and bindings
// built from a nil service are not available.
func (b Binding) Available() bool { return b.status != nil && b.subscribe != nil }

// Authenticated reports whether the provider currently has a usable login. It
// is false when no service backs the binding.
func (b Binding) Authenticated() bool {
	return b.authenticated != nil && b.authenticated()
}

// Status returns the provider's raw status value, such as CodeStatus or
// APIKeyStatus, or nil when no service backs the binding. Snapshot is the
// provider-neutral form.
func (b Binding) Status() any {
	if b.status == nil {
		return nil
	}
	return b.status()
}

// Snapshot returns the provider-neutral auth state, adding the live warning and
// the redacted saved-account list when the binding has them. It is the zero
// Snapshot when the binding has no snapshot source.
func (b Binding) Snapshot() Snapshot {
	if b.snapshot == nil {
		return Snapshot{}
	}
	snapshot := b.snapshot()
	if b.warning != nil {
		snapshot.Warning = b.warning()
	}
	if b.accounts != nil {
		accounts := b.accounts.AccountsSnapshot()
		snapshot.Accounts = &accounts
	}
	return snapshot
}

// AccountsAvailable reports whether the binding supports saved accounts.
func (b Binding) AccountsAvailable() bool { return b.accounts != nil }

// ImportCurrentAccount saves the provider's current host login as a new saved
// account named label. It returns ErrUnsupportedFlow when the binding has no
// saved accounts.
func (b Binding) ImportCurrentAccount(ctx context.Context, label string) error {
	if b.accounts == nil {
		return ErrUnsupportedFlow
	}
	return b.accounts.ImportCurrent(ctx, label)
}

// StartAccountLogin starts a provider login for a new saved account named
// label, or to reconnect saved account accountID, and returns the login's
// initial state. It returns ErrUnsupportedFlow when the binding has no saved
// accounts.
func (b Binding) StartAccountLogin(ctx context.Context, label, accountID string) (LoginSnapshot, error) {
	if b.accounts == nil {
		return LoginSnapshot{}, ErrUnsupportedFlow
	}
	return b.accounts.StartAccountLogin(ctx, label, accountID)
}

// ActivateAccount makes saved account accountID the provider's active account.
// It returns ErrUnsupportedFlow when the binding has no saved accounts.
func (b Binding) ActivateAccount(ctx context.Context, accountID string) error {
	if b.accounts == nil {
		return ErrUnsupportedFlow
	}
	return b.accounts.ActivateAccount(ctx, accountID)
}

// DeleteAccount removes saved account accountID. It returns ErrUnsupportedFlow
// when the binding has no saved accounts.
func (b Binding) DeleteAccount(ctx context.Context, accountID string) error {
	if b.accounts == nil {
		return ErrUnsupportedFlow
	}
	return b.accounts.DeleteAccount(ctx, accountID)
}

// Subscribe returns a type-erased view over the caller's original status
// channel. No bridge channel is introduced, so buffering and slow-subscriber
// behavior remain owned by the underlying auth service.
func (b Binding) Subscribe() (Subscription, error) {
	if b.subscribe == nil {
		return Subscription{}, ErrUnsupportedFlow
	}
	return b.subscribe(), nil
}

// SubscribeSnapshots converts provider-specific status notifications into
// the stable auth contract while retaining the original service's buffering
// and subscriber lifetime.
func (b Binding) SubscribeSnapshots() (Subscription, error) {
	if b.snapshotSub == nil {
		return Subscription{}, ErrUnsupportedFlow
	}
	updates := b.snapshotSub()
	return Subscription{
		next: func(ctx context.Context) (any, bool) {
			if _, ok := updates.Next(ctx); !ok {
				return nil, false
			}
			return b.Snapshot(), true
		},
		close: updates.Close,
	}, nil
}

// StartCode starts the authorization-code login, or resumes the running one,
// and returns its authorization URL. It returns ErrUnsupportedFlow for a
// binding without a code login.
func (b Binding) StartCode(ctx context.Context) (result CodeStartResult, err error) {
	defer func() { b.record(ctx, coreaudit.ActionSettingsAgentConnect, "start", err) }()
	if b.startCode == nil {
		return CodeStartResult{}, ErrUnsupportedFlow
	}
	return b.startCode(ctx)
}

// SubmitCode passes the authorization code the user pasted to the running code
// login and waits for completion or a plan prompt. It returns ErrUnsupportedFlow for a
// binding without a code login.
func (b Binding) SubmitCode(ctx context.Context, code string) (err error) {
	defer func() { b.record(ctx, coreaudit.ActionSettingsAgentConnect, "code", err) }()
	if b.submitCode == nil {
		return ErrUnsupportedFlow
	}
	return b.submitCode(ctx, code)
}

// SubmitPlan answers the current plan prompt and waits for sign-in to finish.
func (b Binding) SubmitPlan(ctx context.Context, plan LoginPlanSelection) (err error) {
	defer func() { b.record(ctx, coreaudit.ActionSettingsAgentConnect, "plan", err) }()
	if b.submitPlan == nil {
		return ErrUnsupportedFlow
	}
	return b.submitPlan(ctx, plan)
}

// CancelCode stops the running code login, if any. It returns
// ErrUnsupportedFlow for a binding without a code login.
func (b Binding) CancelCode(ctx context.Context) (err error) {
	defer func() { b.record(ctx, coreaudit.ActionSettingsAgentDisconnect, "cancel", err) }()
	if b.cancelCode == nil {
		return ErrUnsupportedFlow
	}
	return b.cancelCode(ctx)
}

// IsCodeInputError reports whether err from a code login is the caller's
// mistake, such as a missing code or no login in progress, rather than a login
// failure. It is false for a binding without a code login.
func (b Binding) IsCodeInputError(err error) bool {
	return b.isCodeInputError != nil && b.isCodeInputError(err)
}

// StartDevice starts the device-code login, or returns the one still active,
// and returns its state once the CLI has printed the verification URL and user
// code or a wait limit passes. It returns ErrUnsupportedFlow for a binding
// without a device login.
func (b Binding) StartDevice(ctx context.Context) (state DeviceState, err error) {
	defer func() { b.record(ctx, coreaudit.ActionSettingsAgentConnect, "device", err) }()
	if b.startDevice == nil {
		return DeviceState{}, ErrUnsupportedFlow
	}
	return b.startDevice(ctx)
}

// SetAPIKey validates and saves the provider's API key. It returns
// ErrUnsupportedFlow for a binding without an API key flow.
func (b Binding) SetAPIKey(ctx context.Context, key string) error {
	if b.setAPIKey == nil {
		return ErrUnsupportedFlow
	}
	return b.setAPIKey(ctx, key)
}

// SetAPIKeyAccount saves key as a new API key account named label, or as saved
// account accountID's key. When the binding has no API key accounts, or label
// and accountID are both blank, it falls back to SetAPIKey.
func (b Binding) SetAPIKeyAccount(ctx context.Context, label, accountID, key string) error {
	if b.setAPIKeyAccount == nil || !b.AccountsAvailable() ||
		(strings.TrimSpace(label) == "" && strings.TrimSpace(accountID) == "") {
		return b.SetAPIKey(ctx, key)
	}
	return b.setAPIKeyAccount(ctx, label, accountID, key)
}

// DeleteAPIKey removes the provider's stored API key, or every saved API key
// account when they are enabled. It returns ErrUnsupportedFlow for a binding
// without an API key flow.
func (b Binding) DeleteAPIKey(ctx context.Context) error {
	if b.deleteAPIKey == nil {
		return ErrUnsupportedFlow
	}
	return b.deleteAPIKey(ctx)
}

// record writes one provider-credential entry for step of a login when the
// binding has an audit recorder.
func (b Binding) record(ctx context.Context, action, step string, err error) {
	if b.audit == nil {
		return
	}
	target := coreaudit.Target{Type: coreaudit.TargetAgent, ID: string(b.id), Name: string(b.id)}
	b.audit.Record(ctx, coreaudit.Result(action, target, coreaudit.Meta{"step": step}, err))
}

// Next blocks until the next status value arrives and returns it. It returns
// false when the subscription has ended or ctx is done; a nil ctx waits with no
// deadline, and a zero Subscription returns false at once.
func (s Subscription) Next(ctx context.Context) (any, bool) {
	if s.next == nil {
		return nil, false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return s.next(ctx)
}

// Close ends the subscription and unsubscribes from the service. Calling it
// again, or on a zero Subscription, does nothing.
func (s Subscription) Close() {
	if s.close != nil {
		s.close()
	}
}

// statusSubscription turns a service's typed Subscribe method into a
// Subscription factory. Each Subscription reads the service's own channel
// directly and unsubscribes at most once, on Close.
func statusSubscription[S any](subscribe func() (<-chan S, func())) func() Subscription {
	return func() Subscription {
		statuses, unsubscribe := subscribe()
		var closeOnce sync.Once
		return Subscription{
			next: func(ctx context.Context) (any, bool) {
				select {
				case status, ok := <-statuses:
					return status, ok
				case <-ctx.Done():
					return nil, false
				}
			},
			close: func() {
				closeOnce.Do(unsubscribe)
			},
		}
	}
}
