package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Tags reads the local tags of one checkout.
type Tags struct {
	// git runs commands in the checkout.
	git command
}

// Commit returns the commit tag points at, or ErrRefNotFound when there is no
// such tag. Only refs/tags is consulted, so a branch of the same name never
// answers for a release.
func (t Tags) Commit(ctx context.Context, tag string) (string, error) {
	commit, err := t.git.output(ctx, "rev-parse", "--verify", "--quiet", "refs/tags/"+tag+"^{commit}")
	if exited(err, 1) {
		return "", fmt.Errorf("%w: tag %s", ErrRefNotFound, tag)
	}
	return commit, err
}

// List returns the names of local tags matching any of the glob patterns, or
// every tag without patterns.
func (t Tags) List(ctx context.Context, patterns ...string) ([]string, error) {
	return t.git.lines(ctx, append([]string{"tag", "--list"}, patterns...)...)
}

// PointingAt returns the names of local tags on commit that match any of the
// glob patterns, or every tag on it without patterns.
func (t Tags) PointingAt(ctx context.Context, commit string, patterns ...string) ([]string, error) {
	return t.git.lines(ctx, append([]string{"tag", "--points-at", commit, "--list"}, patterns...)...)
}

// Nearest returns the closest tag reachable from rev that matches any of the
// glob patterns, by commit distance. It returns ErrNoTag when none is.
func (t Tags) Nearest(ctx context.Context, rev string, patterns ...string) (string, error) {
	args := []string{"describe", "--tags", "--abbrev=0"}
	for _, pattern := range patterns {
		args = append(args, "--match", pattern)
	}
	tag, err := t.git.output(ctx, append(args, rev)...)
	if err != nil && undescribable(err) {
		return "", fmt.Errorf("%w: %s", ErrNoTag, rev)
	}
	return tag, err
}

// undescribable reports whether describe failed because no tag matched, which
// git reports as "No names found, cannot describe anything." or "No tags can
// describe '<commit>'." rather than with a distinct exit status.
func undescribable(err error) bool {
	var failure *Error
	if !errors.As(err, &failure) || failure.Code != 128 {
		return false
	}
	detail := strings.ToLower(failure.Detail)
	return strings.Contains(detail, "cannot describe") || strings.Contains(detail, "can describe")
}
