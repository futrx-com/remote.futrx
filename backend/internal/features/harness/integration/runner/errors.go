package runner

import "errors"

// ErrLineTooLong means the CLI printed a line longer than the runner reads;
// the line was skipped.
var ErrLineTooLong = errors.New("harness output line is too long")

// ErrUnsupportedSignIn means the bridge cannot yet run the harness's first
// sign-in method: it runs external sign-in, or none, so far.
var ErrUnsupportedSignIn = errors.New("the adapter bridge does not run this sign-in method yet")

// ErrPlanModeUnsupported means a plan-mode run reached a harness whose
// manifest does not claim plan mode.
var ErrPlanModeUnsupported = errors.New("this harness has no plan mode")

// ErrAssetsNeedProject means a host run's launch spec placed assets, which
// only a project container takes.
var ErrAssetsNeedProject = errors.New("launch assets need a project container")
