// Package git owns every git operation the host installer and updater run
// against the installed checkout: fetching releases and candidates, resolving
// refs and tags, and moving the worktree. The bootstrap clone stays in
// infra/install.sh, which runs before Go exists. Commands go through
// host.Runner, never prompt for credentials, and fail with errors that carry
// no token.
//
// A Repository is one checkout. Its operations are grouped by topic into small
// views, so each file holds one type: Refs resolves names to commits, Tags
// reads local tags and Origin fetches from the origin remote. Release policy
// (which tags count as releases and how they order) belongs to the release
// package, built on top of this one.
package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Repository is one git checkout on the host.
type Repository struct {
	// git runs commands in the checkout.
	git command
}

// State is what a directory holds, as far as installing a checkout is
// concerned.
type State int

const (
	// Missing means the directory does not exist.
	Missing State = iota
	// NotCheckout means the directory exists without a .git directory, so
	// the installer must not clone over it.
	NotCheckout
	// Checkout means the directory is a git checkout.
	Checkout
)

// Open returns the checkout at dir, run through runner. It does not touch the
// disk; use Inspect to learn whether dir is a checkout.
func Open(runner host.Runner, dir string) Repository {
	return Repository{git: command{runner: runner, dir: dir}}
}

// Dir returns the checkout's directory.
func (r Repository) Dir() string {
	return r.git.dir
}

// Inspect reports whether the directory is missing, a checkout, or something
// else. A checkout has a .git directory, as the installer's own clone always
// does; a .git file (a linked worktree) is not treated as an installation.
func (r Repository) Inspect() (State, error) {
	if _, err := os.Stat(r.git.dir); errors.Is(err, fs.ErrNotExist) {
		return Missing, nil
	} else if err != nil {
		return Missing, err
	}
	info, err := os.Stat(filepath.Join(r.git.dir, ".git"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return NotCheckout, nil
	case err != nil:
		return NotCheckout, err
	case !info.IsDir():
		return NotCheckout, nil
	}
	return Checkout, nil
}

// ResetHard moves HEAD, the index and the worktree to rev, discarding local
// changes. The installer uses it to select a release or candidate commit.
func (r Repository) ResetHard(ctx context.Context, rev string) error {
	_, err := r.git.output(ctx, "reset", "--hard", rev)
	return err
}

// Refs resolves names to commits in the checkout.
func (r Repository) Refs() Refs {
	return Refs{git: r.git}
}

// Tags reads the checkout's local tags.
func (r Repository) Tags() Tags {
	return Tags{git: r.git}
}

// Origin talks to the checkout's origin remote.
func (r Repository) Origin() Origin {
	return Origin{git: r.git}
}

// String names the state for logs and test failures.
func (s State) String() string {
	switch s {
	case Missing:
		return "missing"
	case NotCheckout:
		return "not a checkout"
	case Checkout:
		return "checkout"
	}
	return "unknown"
}
