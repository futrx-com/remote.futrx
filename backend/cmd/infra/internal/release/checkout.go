package release

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
)

// Checkout reads the release a git checkout holds: its release tags, the
// release a candidate builds on, and the version a build from it is stamped
// with. The git commands live in the git package; this type owns the policy.
type Checkout struct {
	// Repo is the checkout.
	Repo git.Repository
}

// Selection is the release or candidate Select moved the checkout to.
type Selection struct {
	// Ref is the selected ref: the requested one, or the latest release tag.
	Ref string
	// Commit is the commit Ref resolved to, now checked out.
	Commit string
	// Previous is the commit checked out before the selection.
	Previous string
	// Moved reports that HEAD changed, so the code now on disk is not the
	// code the caller runs.
	Moved bool
	// Legacy reports that Commit predates remote-infra (it has no
	// InfraEntryPoint), so only that release's own shell entry points can
	// converge it.
	Legacy bool
}

var (
	// ErrRefMismatch means a selected release or candidate ref is not the
	// checkout's HEAD, or does not resolve.
	ErrRefMismatch = errors.New("selected ref does not match the checkout")
	// ErrNoRelease means origin has no complete numeric release tag to
	// select.
	ErrNoRelease = errors.New("no complete numeric release tag is available")
)

// fullSHAPattern matches an intentional 40-character candidate commit.
var fullSHAPattern = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

const (
	// tagPattern selects tags that may be numeric releases.
	tagPattern = "[0-9]*"
	// prefixedTagPattern selects tags that may be "v"-prefixed releases.
	prefixedTagPattern = "v[0-9]*"
	// shortSHALength is how many hex digits of a candidate commit a qa-
	// version carries.
	shortSHALength = 12
	// InfraEntryPoint is the remote-infra command's main package file. A
	// release without it predates remote-infra.
	InfraEntryPoint = "backend/cmd/infra/main.go"
)

// Select moves the checkout to the release an install or update converges:
// Resolve, then MoveTo.
func (c Checkout) Select(ctx context.Context, requested string) (Selection, error) {
	selection, err := c.Resolve(ctx, requested)
	if err != nil {
		return Selection{}, err
	}
	return c.MoveTo(ctx, selection)
}

// Resolve chooses the release an install or update converges without moving
// the checkout. It fetches origin's tags, pruning withdrawn ones, so a
// retracted release is never selected. requested may be a release tag, a
// branch or a commit; a tag wins over a branch of the same name, and a ref
// missing locally (such as a candidate commit) is fetched. Without requested,
// the highest complete numeric release tag is selected, never an untagged
// main. Legacy is set when the commit predates remote-infra, so a caller can
// refuse it before anything changes.
func (c Checkout) Resolve(ctx context.Context, requested string) (Selection, error) {
	refs := c.Repo.Refs()
	previous, err := refs.Head(ctx)
	if err != nil {
		return Selection{}, err
	}
	if err := c.Repo.Origin().FetchTags(ctx); err != nil {
		return Selection{}, err
	}
	selection := Selection{Ref: requested, Previous: previous}
	if selection.Ref == "" {
		latest, ok, err := c.LatestTag(ctx)
		if err != nil {
			return Selection{}, err
		}
		if !ok {
			return Selection{}, ErrNoRelease
		}
		selection.Ref = latest
	}
	if selection.Commit, err = refs.Ensure(ctx, selection.Ref); err != nil {
		return Selection{}, err
	}
	hasInfra, err := refs.Contains(ctx, selection.Commit, InfraEntryPoint)
	if err != nil {
		return Selection{}, err
	}
	selection.Legacy = !hasInfra
	return selection, nil
}

// MoveTo resets the checkout to the resolved selection's commit and returns
// the selection with Moved set.
func (c Checkout) MoveTo(ctx context.Context, selection Selection) (Selection, error) {
	if err := c.Repo.ResetHard(ctx, selection.Commit); err != nil {
		return Selection{}, err
	}
	selection.Moved = selection.Commit != selection.Previous
	return selection, nil
}

// CurrentVersion returns the nearest numeric release tag reachable from HEAD,
// or "" when there is none.
func (c Checkout) CurrentVersion(ctx context.Context) string {
	version, err := c.Repo.Tags().Nearest(ctx, "HEAD", tagPattern, prefixedTagPattern)
	if err != nil {
		return ""
	}
	return version
}

// LatestTag returns the highest complete numeric release tag in the checkout.
func (c Checkout) LatestTag(ctx context.Context) (string, bool, error) {
	tags, err := c.Repo.Tags().List(ctx, tagPattern, prefixedTagPattern)
	if err != nil {
		return "", false, err
	}
	tag, ok := Highest(tags)
	return tag, ok, nil
}

// CandidateBaseline returns the highest release incorporated into commit. A
// normal release is an ancestor of the candidate. In the main <- qa release
// flow the tagged merge commit is not merged back into qa, so one of its
// parents is the candidate's ancestor instead.
func (c Checkout) CandidateBaseline(ctx context.Context, commit string) (string, bool, error) {
	tags, err := c.Repo.Tags().List(ctx, tagPattern, prefixedTagPattern)
	if err != nil {
		return "", false, err
	}
	refs := c.Repo.Refs()
	var incorporated []string
	for _, tag := range tags {
		tagCommit, err := refs.Commit(ctx, tag)
		if err != nil {
			continue
		}
		if c.ancestor(ctx, tagCommit, commit) {
			incorporated = append(incorporated, tag)
			continue
		}
		parents, err := refs.Parents(ctx, tagCommit)
		if err != nil || len(parents) < 2 {
			continue
		}
		for _, parent := range parents {
			if c.ancestor(ctx, parent, commit) {
				incorporated = append(incorporated, tag)
				break
			}
		}
	}
	tag, ok := Highest(incorporated)
	return tag, ok, nil
}

// BuildVersion returns the version to stamp into a backend built from HEAD.
// A selected release tag is kept exactly, even when another release tag
// points at the same commit. A selected 40-character candidate SHA becomes
// "qa-<baseline>-<short SHA>" (or "qa-<short SHA>" without a reachable
// release). Without a selected ref, the highest release tag on HEAD is used,
// and an untagged checkout is "dev". A selected ref that does not resolve to
// HEAD returns ErrRefMismatch.
func (c Checkout) BuildVersion(ctx context.Context, selectedRef string) (string, error) {
	refs := c.Repo.Refs()
	head, err := refs.Head(ctx)
	if err != nil {
		return "", err
	}

	if Numeric(selectedRef) {
		selected, err := c.Repo.Tags().Commit(ctx, selectedRef)
		if err != nil || selected != head {
			return "", fmt.Errorf("%w: release %s", ErrRefMismatch, selectedRef)
		}
		return selectedRef, nil
	}

	if fullSHAPattern.MatchString(selectedRef) {
		selected, err := refs.Commit(ctx, selectedRef)
		if err != nil || selected != head {
			return "", fmt.Errorf("%w: candidate %s", ErrRefMismatch, selectedRef)
		}
		short, err := refs.Abbreviate(ctx, head, shortSHALength)
		if err != nil {
			return "", err
		}
		if baseline, ok, _ := c.CandidateBaseline(ctx, head); ok {
			return "qa-" + baseline + "-" + short, nil
		}
		return "qa-" + short, nil
	}

	tags, err := c.Repo.Tags().PointingAt(ctx, head, tagPattern, prefixedTagPattern)
	if err == nil {
		if tag, ok := Highest(tags); ok {
			return tag, nil
		}
	}
	return "dev", nil
}

// ancestor reports whether ancestor is an ancestor of commit, treating a
// commit git cannot compare (such as one missing from a shallow clone) as
// not incorporated.
func (c Checkout) ancestor(ctx context.Context, ancestor, commit string) bool {
	ok, err := c.Repo.Refs().IsAncestor(ctx, ancestor, commit)
	return err == nil && ok
}
