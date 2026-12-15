package runner

import "errors"

// ErrLineTooLong means the CLI printed a line longer than the runner reads;
// the line was skipped.
var ErrLineTooLong = errors.New("harness output line is too long")

// ErrUnsupportedSignIn means the bridge cannot yet run the harness's first
// sign-in method: it runs external, pasted-code, device-code, and api-key
// sign-in, or none, and saved accounts of a file-based login kept in files
// or of an api-key method, so far without a key form of several fields, saved
// accounts of a login kept in a folder, or a login kept in both files and a
// folder.
var ErrUnsupportedSignIn = errors.New("the adapter bridge does not run this sign-in method yet")

// ErrPlanModeUnsupported means a plan-mode run reached a harness whose
// manifest does not claim plan mode.
var ErrPlanModeUnsupported = errors.New("this harness has no plan mode")

// ErrAssetsNeedProject means a host run's launch spec placed assets, which
// only a project container takes.
var ErrAssetsNeedProject = errors.New("launch assets need a project container")

// ErrAssetsUnavailable means a project run's launch spec placed assets, but
// the platform was built without a way to place them.
var ErrAssetsUnavailable = errors.New("launch assets cannot be placed in project containers")

// ErrNoLauncher means the bridge was built without a way to start login
// commands.
var ErrNoLauncher = errors.New("no launcher for login commands")

// ErrCLINotInstalled means a sign-in could not start because the harness's
// CLI is not installed on the host.
var ErrCLINotInstalled = errors.New("the CLI is not installed on this server")

// ErrCodeRequired means a sign-in code was submitted empty.
var ErrCodeRequired = errors.New("paste the code the sign-in page shows")

// ErrNoSignIn means a code arrived while no sign-in was running.
var ErrNoSignIn = errors.New("no sign-in is running; start sign-in again")

// ErrInvalidHeader means a Machine fetch was given a header that is empty or
// would split into several.
var ErrInvalidHeader = errors.New("invalid fetch header")

// ErrNoPlanLimits means a saved account's plan-limit read answered without
// any limits.
var ErrNoPlanLimits = errors.New("the CLI reported no plan limits for this account")

// ErrConversationEnded means a CLI driven by Machine.Converse exited with a
// failure before its protocol finished.
var ErrConversationEnded = errors.New("the CLI exited before the conversation finished")

// ErrUnusableSetting means a Credentials.Settings file on the host is too
// large or not a regular file, so it is not published into containers.
var ErrUnusableSetting = errors.New("the setting file cannot be published")

// ErrNoAPIKey means a run of an api-key harness found no key the caller may
// use.
var ErrNoAPIKey = errors.New("no API key")

// ErrForeignLoginFile means an adapter's AccountKeeper wrote a login file
// that is neither a credential file nor a file directly inside the
// credential folder.
var ErrForeignLoginFile = errors.New("the login names a file outside the credentials")
