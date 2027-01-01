// Package adapter is the single contract a harness CLI implements to run in
// Remote: RemoteHarnessAdapter. The adapter only describes the CLI and
// translates between it and Remote: a Manifest of plain data, including the
// options users can set over the CLI, the launch arguments for a run, a
// Protocol that turns the CLI's output into Events
// and Remote's input into bytes, a failure classifier, and capability
// discovery, plus optional interfaces for what only some CLIs do. Everything
// else is the platform's: starting and stopping processes, the run
// Lifecycle, accounts, credentials, containers, and timeouts.
//
// Nothing in this package performs I/O. When an adapter needs its CLI or the
// CLI's files outside a run, the platform hands it a Machine. The process
// runner, which belongs in integration/ because it starts processes, feeds
// what it reads to the Protocol and the Lifecycle.
package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// RemoteHarnessAdapter is everything a new harness integration must provide.
// Implementations hold no per-run state; NewProtocol returns the state of one
// process.
type RemoteHarnessAdapter interface {
	// Manifest describes the CLI: identity, install, features, sign-in,
	// home folder, skills, and options. It must return the same value on
	// every call.
	Manifest() Manifest
	// Launch returns the arguments, extra environment, and files that start
	// run in at, turning run.Options into the CLI's own flags,
	// configuration, or variables. The binary is Manifest().Install.Binary.
	Launch(run Run, at LaunchContext) (LaunchSpec, error)
	// NewProtocol returns the protocol state for one process of run. A
	// two-way protocol may carry run.Options in its requests.
	NewProtocol(run Run) Protocol
	// ClassifyFailure maps a failed run to a typed error, such as
	// service.ErrSessionNotFound, service.ErrContextLimit, ErrNotSignedIn, or
	// ErrRateLimited. It returns nil when the failure is not recognized.
	ClassifyFailure(failure Failure) error
	// Capabilities lists the CLI's models, efforts, and modes for login,
	// asking the CLI through login.Machine or the vendor with login.Keys.
	// When discovery fails it returns its fallback catalog with a warning,
	// together with the error.
	Capabilities(ctx context.Context, login Login) (service.Capabilities, error)
}

// Preparer is implemented by an adapter that needs network or CLI work
// before a launch, such as resolving the model against the models the run's
// key may use. The platform calls Prepare after choosing the login and
// before Launch, which then receives the prepared run.
type Preparer interface {
	Prepare(ctx context.Context, run Run, login Login) (Preparation, error)
}

// ContextExporter is implemented by an adapter whose manifest sets
// Handoff.NativeCompaction. For a request whose ContextOperation reads or
// compacts the CLI's own session, the platform calls ExportContext instead
// of running a turn, and reports the result: the plan-limit readings as
// service.EventQuotaUpdated, the items as service.EventNativeContext, and
// the usage on the run's completion, which the platform records like a
// run's. An export that fails still has the plan-limit readings it
// returns recorded.
type ContextExporter interface {
	ExportContext(ctx context.Context, req service.RunRequest, login Login) (ContextExport, error)
}

// QuotaReader is implemented by an adapter whose manifest sets
// Platform.Quota. It reads one login's plan limits on demand; the platform
// decides which logins to read and when.
type QuotaReader interface {
	ReadQuota(ctx context.Context, login Login) ([]service.Quota, error)
}

// LimitResetter is implemented by an adapter whose manifest sets
// Platform.LimitResets. ReadPlanLimits reads what ReadQuota does and the
// usage-limit resets saved up on the plan; the platform calls it in place of
// ReadQuota. UseLimitReset uses one reset, which cannot be undone, and
// returns the vendor's answer.
type LimitResetter interface {
	ReadPlanLimits(ctx context.Context, login Login) (service.PlanLimits, error)
	UseLimitReset(ctx context.Context, login Login, request service.LimitResetRequest) (service.LimitResetOutcome, error)
}

// FailureReader is implemented by an adapter whose CLI may keep why a run
// failed only in its own files, not in its output. After a failed run, the
// platform calls ReadFailure with the failure and the run's login, whose
// Machine is where the run ran, in the run's folder. A non-nil error
// replaces what ClassifyFailure returned; nil keeps it.
type FailureReader interface {
	ReadFailure(ctx context.Context, failure Failure, login Login) error
}

// LoginPlanReader recognizes a plan menu after a pasted authorization code.
// LoginPlans returns the display labels in terminal order (numbered from 1)
// once the whole prompt has arrived, or nil while the CLI is still working.
type LoginPlanReader interface {
	LoginPlans(output string) []string
}

// CredentialChecker is implemented by an adapter with a file-based login
// that can tell whether a login is usable beyond its credential files
// existing, such as a refresh token being present or the login being a
// subscription rather than an API key. The platform asks it for the sign-in
// status, when a login command ends, and before and after copying a login
// into a container. CheckLogin returns nil for a usable login, ErrNotSignedIn
// for none, or an error saying why the login cannot be used.
type CredentialChecker interface {
	CheckLogin(ctx context.Context, login Login) error
}

// KeyValidator is implemented by every adapter with an AuthAPIKey sign-in
// method. The platform checks stored keys' format before using them, and
// validates new keys with the vendor before saving them. keys holds the
// method's field values by variable name.
type KeyValidator interface {
	// ValidateKeyFormat rejects keys of the wrong kind without network
	// access.
	ValidateKeyFormat(method string, keys map[string]string) error
	// ValidateKey checks keys with the vendor.
	ValidateKey(ctx context.Context, method string, keys map[string]string) error
}

// ExtensionManager is implemented by an adapter whose manifest lists
// Extensions.Kinds. It manages what is installed in a login's CLI home,
// through login.Machine, for the kinds the manifest lists: what is there,
// installing from a source such as a marketplace name or URL, removing, and
// turning an extension on or off. Install and remove run the CLI's own
// commands; the platform decides who may call them.
type ExtensionManager interface {
	ListExtensions(ctx context.Context, login Login) ([]Extension, error)
	InstallExtension(ctx context.Context, login Login, kind ExtensionKind, source string) (Extension, error)
	RemoveExtension(ctx context.Context, login Login, kind ExtensionKind, id string) error
	SetExtensionEnabled(ctx context.Context, login Login, kind ExtensionKind, id string, enabled bool) error
}

// AccountKeeper is implemented by an adapter whose file-based sign-in
// method keeps SavedAccounts. The platform stores each account's login,
// places it in the account's isolated CLI home for its runs, and copies a
// refreshed one back; the adapter says which part of the credential files
// is one account's login, whose it is, and whether the CLI accepts it. It
// does no I/O: files are given and returned as contents, by their name in
// Credentials.Files, and each file directly inside Credentials.Directory by
// its path relative to the CLI home, such as "credentials/token.json". A
// login in a folder is the whole folder: a file of the folder that
// WriteLogin leaves out of what it returns is removed.
type AccountKeeper interface {
	// ReadLogin returns the one account's login that files hold, leaving
	// out what belongs to the home rather than the account, such as
	// settings or other tools' tokens. A missing file is absent from files.
	// It returns an error wrapping ErrNotSignedIn when files hold no login.
	ReadLogin(method string, files map[string][]byte) (json.RawMessage, error)
	// WriteLogin returns files with login in place of the login they held,
	// keeping everything else in them. A file missing from files starts
	// empty. It returns an error when login is not one of method's.
	WriteLogin(method string, files map[string][]byte, login json.RawMessage) (map[string][]byte, error)
	// AccountIdentity returns the stable identifiers login records for its
	// account, such as an account ID or an email, under keys of the
	// adapter's choosing; none when it records none. Two logins with an
	// identifier in common and none in conflict are the same account.
	AccountIdentity(method string, login json.RawMessage) map[string]string
	// DescribeAccount asks the CLI, through login.Machine, whose home holds
	// the login, whether it is a usable login of method, and returns its
	// email and plan. The CLI may refresh the login's files meanwhile; the
	// platform reads them back and keeps the refreshed login.
	DescribeAccount(ctx context.Context, login Login) (AccountProfile, error)
	// SessionFiles returns patterns, relative to the CLI home, matching the
	// files of native session id, such as "projects/*/<id>.jsonl". A resume
	// that may only continue in its account's isolated home is refused
	// unless one matches there.
	SessionFiles(id string) []string
}

// ImportedLogin identifies the single vendor in a saved CLI login.
type ImportedLogin interface {
	ConcurrentLogin
	ModelProvider(json.RawMessage) string
}

// Renewal tells the runner how to renew in a private host CLI home. Env
// applies only to that short-lived command. No secret belongs in its args.
type Renewal struct {
	// Exchange renews directly when the native client has no refresh command.
	Exchange func(context.Context) (json.RawMessage, error)
	Env      []string
	Run      func(context.Context, Machine) error
}

// ConcurrentLogin builds an access-only login for every isolated chat home.
// Return false if the access token cannot be used through the given time.
// Never include renewal credentials in this copy.
type ConcurrentLogin interface {
	Renewal(login json.RawMessage) (Renewal, bool)
	AccessOnly(login json.RawMessage, validThrough time.Time) (json.RawMessage, bool)
}

// ImageViewer is implemented by an adapter some of whose models cannot view
// images. A handoff gives a model that cannot a note in place of image
// files it could not open. Without it, every model views images.
type ImageViewer interface {
	ViewsImages(model string) bool
}

// HistoryImporter is implemented by an adapter that turns another harness's
// history into its own input. Without it the platform uses
// service.PromptWithHistory.
type HistoryImporter interface {
	HistoryInput(history harness.History, prompt string) (string, string, error)
}

// ContextExport is what a context export produced: the JSON array of native
// items the receiver imports, and what the CLI reported while compacting,
// its usage and plan-limit readings, which the platform records like a
// run's. A read without the CLI has only Items.
type ContextExport struct {
	Items  json.RawMessage
	Usage  *service.Usage
	Quotas []service.Quota
	// SessionID is the isolated native session the export left behind,
	// when it left one: a receiver that compacted incoming history names
	// the session a later run restores (RestoreCompactedSession).
	SessionID string
}

// AccountProfile is what the CLI says about one saved account's login.
type AccountProfile struct {
	Email string
	// Plan is the subscription, such as "max".
	Plan string
}

// Failure is what the platform knows about a run that did not complete.
type Failure struct {
	// Run is the run that failed, so a classifier can tell the session or
	// checkpoint it asked for from another one a message names.
	Run Run
	// ExitCode is the process exit code, or -1 when it did not exit on its
	// own or never started.
	ExitCode int
	// Stderr is the tail of the process's standard error.
	Stderr string
	// Err is the platform's error, such as the exit or start error.
	Err error
	// Event is the EventFailed the protocol decoded, if any.
	Event *Event
	// Started reports whether a turn began, so the CLI took the input. A
	// missing session or checkpoint only means the request was refused
	// when it had not.
	Started bool
}

// Validate reports whether a is complete enough to register: its manifest is
// valid, and its feature flags and optional interfaces agree. It returns
// ErrInvalidManifest or ErrFeatureMismatch errors, joined.
func Validate(a RemoteHarnessAdapter) error {
	if a == nil {
		return fmt.Errorf("%w: adapter is nil", ErrInvalidManifest)
	}
	manifest := a.Manifest()
	if err := manifest.Validate(); err != nil {
		return err
	}
	_, quota := a.(QuotaReader)
	_, resets := a.(LimitResetter)
	_, exporter := a.(ContextExporter)
	_, keys := a.(KeyValidator)
	_, checker := a.(CredentialChecker)
	_, extensions := a.(ExtensionManager)
	_, keeper := a.(AccountKeeper)
	_, imported := a.(ImportedLogin)
	return errors.Join(
		require("imported logins", manifest.Auth.has(AuthImported), "ImportedLogin", imported),
		agree("Platform.Quota", manifest.Features.Platform.Quota, "QuotaReader", quota),
		agree("Platform.LimitResets", manifest.Features.Platform.LimitResets, "LimitResetter", resets),
		agree("Extensions.Kinds", len(manifest.Extensions.Kinds) > 0, "ExtensionManager", extensions),
		agree("Handoff.NativeCompaction", manifest.Features.Handoff.NativeCompaction, "ContextExporter", exporter),
		agree("an api-key sign-in method", manifest.Auth.has(AuthAPIKey), "KeyValidator", keys),
		require("CredentialChecker", checker, "a file-based sign-in method", manifest.Auth.has(AuthDeviceCode, AuthPastedCode)),
		agree("saved accounts of a file-based sign-in method", manifest.Auth.keepsFileAccounts(), "AccountKeeper", keeper),
	)
}

// agree returns ErrFeatureMismatch when the manifest claims feature but the
// adapter lacks iface, or the adapter has iface for a feature not claimed.
func agree(feature string, claimed bool, iface string, implemented bool) error {
	switch {
	case claimed && !implemented:
		return fmt.Errorf("%w: %s needs %s", ErrFeatureMismatch, feature, iface)
	case implemented && !claimed:
		return fmt.Errorf("%w: %s serves %s, which the manifest does not claim", ErrFeatureMismatch, iface, feature)
	default:
		return nil
	}
}

// require returns ErrFeatureMismatch when the adapter has iface but the
// manifest lacks the condition it serves.
func require(iface string, implemented bool, condition string, holds bool) error {
	if implemented && !holds {
		return fmt.Errorf("%w: %s needs %s", ErrFeatureMismatch, iface, condition)
	}
	return nil
}
