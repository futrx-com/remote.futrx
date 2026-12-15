package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Refs resolves names to commits in one checkout.
type Refs struct {
	// git runs commands in the checkout.
	git command
}

// Head returns the commit checked out at HEAD.
func (r Refs) Head(ctx context.Context) (string, error) {
	return r.git.output(ctx, "rev-parse", "--verify", "HEAD^{commit}")
}

// Commit returns the commit rev names, peeling annotated tags. It returns
// ErrRefNotFound when rev does not resolve to a commit.
func (r Refs) Commit(ctx context.Context, rev string) (string, error) {
	commit, err := r.git.output(ctx, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if exited(err, 1) {
		return "", fmt.Errorf("%w: %s", ErrRefNotFound, rev)
	}
	return commit, err
}

// Resolve returns the commit ref names, preferring a tag over a branch of the
// same name: a release tag must select the release even if someone pushed a
// branch called "1.2.3". It returns ErrRefNotFound when neither resolves.
func (r Refs) Resolve(ctx context.Context, ref string) (string, error) {
	commit, err := Tags{git: r.git}.Commit(ctx, ref)
	if !errors.Is(err, ErrRefNotFound) {
		return commit, err
	}
	return r.Commit(ctx, ref)
}

// Ensure resolves ref like Resolve, shallow-fetching it from origin first when
// it is not available locally, as a candidate commit on another branch or a
// tag newer than the last fetch is not.
func (r Refs) Ensure(ctx context.Context, ref string) (string, error) {
	commit, err := r.Resolve(ctx, ref)
	if !errors.Is(err, ErrRefNotFound) {
		return commit, err
	}
	if err := (Origin{git: r.git}).FetchRef(ctx, ref); err != nil {
		return "", err
	}
	return r.Resolve(ctx, ref)
}

// IsAncestor reports whether ancestor is an ancestor of (or equal to) commit.
func (r Refs) IsAncestor(ctx context.Context, ancestor, commit string) (bool, error) {
	_, err := r.git.output(ctx, "merge-base", "--is-ancestor", ancestor, commit)
	switch {
	case err == nil:
		return true, nil
	case exited(err, 1):
		return false, nil
	}
	return false, err
}

// Parents returns commit's parent commits, in order; a merge has two or more.
func (r Refs) Parents(ctx context.Context, commit string) ([]string, error) {
	lineage, err := r.git.output(ctx, "rev-list", "--parents", "-n", "1", commit)
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(lineage)
	if len(fields) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrRefNotFound, commit)
	}
	return fields[1:], nil
}

// Contains reports whether commit's tree holds the file or directory at
// path, relative to the repository root. The commit must be available
// locally; a shallow fetch brings its tree.
func (r Refs) Contains(ctx context.Context, commit, path string) (bool, error) {
	listed, err := r.git.output(ctx, "ls-tree", "--full-tree", "--name-only", commit, "--", path)
	if err != nil {
		return false, err
	}
	return listed == path, nil
}

// Abbreviate returns commit shortened to length hex digits, or longer when
// that would be ambiguous in the checkout.
func (r Refs) Abbreviate(ctx context.Context, commit string, length int) (string, error) {
	return r.git.output(ctx, "rev-parse", "--short="+strconv.Itoa(length), commit)
}
