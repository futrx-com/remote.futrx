package release

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Git queries release tags in one checkout.
type Git struct {
	// Runner runs git.
	Runner host.Runner
	// Repo is the checkout's directory.
	Repo string
}

// ErrRefMismatch means a selected release or candidate ref is not the
// checkout's HEAD, or does not resolve.
var ErrRefMismatch = errors.New("selected ref does not match the checkout")

// fullSHAPattern matches an intentional 40-character candidate commit.
var fullSHAPattern = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

// Head returns the commit checked out at HEAD.
func (g Git) Head(ctx context.Context) (string, error) {
	return g.output(ctx, "rev-parse", "--verify", "HEAD^{commit}")
}

// TagCommit returns the commit a tag names and whether the tag exists.
func (g Git) TagCommit(ctx context.Context, tag string) (string, bool) {
	commit, err := g.output(ctx, "rev-parse", "--verify", "--quiet", "refs/tags/"+tag+"^{commit}")
	return commit, err == nil && commit != ""
}

// CurrentVersion returns the nearest numeric release tag reachable from HEAD,
// or "" when there is none.
func (g Git) CurrentVersion(ctx context.Context) string {
	version, err := g.output(ctx, "describe", "--tags", "--abbrev=0", "--match", "[0-9]*", "--match", "v[0-9]*", "HEAD")
	if err != nil {
		return ""
	}
	return version
}

// LatestTag returns the highest complete numeric release tag in the checkout.
func (g Git) LatestTag(ctx context.Context) (string, bool, error) {
	tags, err := g.tags(ctx, "tag", "--list", "[0-9]*", "v[0-9]*")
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
func (g Git) CandidateBaseline(ctx context.Context, commit string) (string, bool, error) {
	tags, err := g.tags(ctx, "tag", "--list", "[0-9]*", "v[0-9]*")
	if err != nil {
		return "", false, err
	}
	var incorporated []string
	for _, tag := range tags {
		tagCommit, err := g.output(ctx, "rev-parse", tag+"^{commit}")
		if err != nil {
			continue
		}
		if g.ancestor(ctx, tagCommit, commit) {
			incorporated = append(incorporated, tag)
			continue
		}
		lineage, err := g.output(ctx, "rev-list", "--parents", "-n", "1", tagCommit)
		if err != nil {
			continue
		}
		fields := strings.Fields(lineage)
		if len(fields) < 3 {
			continue
		}
		for _, parent := range fields[1:] {
			if g.ancestor(ctx, parent, commit) {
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
func (g Git) BuildVersion(ctx context.Context, selectedRef string) (string, error) {
	head, err := g.Head(ctx)
	if err != nil {
		return "", err
	}

	if Numeric(selectedRef) {
		selected, ok := g.TagCommit(ctx, selectedRef)
		if !ok || selected != head {
			return "", fmt.Errorf("%w: release %s", ErrRefMismatch, selectedRef)
		}
		return selectedRef, nil
	}

	if fullSHAPattern.MatchString(selectedRef) {
		selected, err := g.output(ctx, "rev-parse", "--verify", "--quiet", selectedRef+"^{commit}")
		if err != nil || selected != head {
			return "", fmt.Errorf("%w: candidate %s", ErrRefMismatch, selectedRef)
		}
		short, err := g.output(ctx, "rev-parse", "--short=12", head)
		if err != nil {
			return "", err
		}
		if baseline, ok, _ := g.CandidateBaseline(ctx, head); ok {
			return "qa-" + baseline + "-" + short, nil
		}
		return "qa-" + short, nil
	}

	tags, err := g.tags(ctx, "tag", "--points-at", head, "--list", "[0-9]*", "v[0-9]*")
	if err == nil {
		if tag, ok := Highest(tags); ok {
			return tag, nil
		}
	}
	return "dev", nil
}

// ancestor reports whether ancestor is an ancestor of commit.
func (g Git) ancestor(ctx context.Context, ancestor, commit string) bool {
	_, err := g.Runner.Output(ctx, g.git("merge-base", "--is-ancestor", ancestor, commit))
	return err == nil
}

// tags runs a git tag listing and returns one name per non-empty line.
func (g Git) tags(ctx context.Context, args ...string) ([]string, error) {
	out, err := g.Runner.Output(ctx, g.git(args...))
	if err != nil {
		return nil, err
	}
	var tags []string
	for _, line := range strings.Split(out, "\n") {
		if line != "" {
			tags = append(tags, line)
		}
	}
	return tags, nil
}

// output runs git and returns its trimmed standard output.
func (g Git) output(ctx context.Context, args ...string) (string, error) {
	out, err := g.Runner.Output(ctx, g.git(args...))
	return strings.TrimSpace(out), err
}

// git builds a git command against the checkout.
func (g Git) git(args ...string) host.Command {
	return host.Cmd("git", append([]string{"-C", g.Repo}, args...)...)
}
