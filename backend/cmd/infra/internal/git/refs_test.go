package git

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestResolvePrefersTagOverBranch(t *testing.T) {
	origin := newUpstream(t)
	branchCommit := origin.git("rev-parse", "HEAD")
	origin.git("branch", "1.0.0")
	tagCommit := origin.commit("release")
	origin.git("tag", "-a", "1.0.0", "-m", "1.0.0")
	refs := origin.local().Refs()

	cases := []struct {
		ref  string
		want string
	}{
		{"1.0.0", tagCommit},
		{"refs/heads/1.0.0", branchCommit},
		{"main", tagCommit},
		{branchCommit, branchCommit},
	}
	for _, c := range cases {
		if got, err := refs.Resolve(t.Context(), c.ref); err != nil || got != c.want {
			t.Errorf("Resolve(%q) = %s, %v; want %s", c.ref, got, err, c.want)
		}
	}
	if _, err := refs.Resolve(t.Context(), "missing"); !errors.Is(err, ErrRefNotFound) {
		t.Fatalf("Resolve(missing) err = %v, want ErrRefNotFound", err)
	}
}

func TestEnsureFetchesMissingRef(t *testing.T) {
	origin := newUpstream(t)
	origin.git("switch", "--quiet", "-c", "candidate")
	candidate := origin.commit("candidate")
	origin.git("switch", "--quiet", "main")
	repo := origin.clone()
	refs := repo.Refs()

	if _, err := refs.Commit(t.Context(), candidate); !errors.Is(err, ErrRefNotFound) {
		t.Fatalf("candidate resolved before fetching: %v", err)
	}
	if got, err := refs.Ensure(t.Context(), candidate); err != nil || got != candidate {
		t.Fatalf("Ensure(candidate) = %s, %v; want %s", got, err, candidate)
	}
	if err := repo.ResetHard(t.Context(), candidate); err != nil {
		t.Fatalf("reset to the fetched candidate: %v", err)
	}

	missing := "0123456789012345678901234567890123456789"
	_, err := refs.Ensure(t.Context(), missing)
	var failure *Error
	if !errors.As(err, &failure) {
		t.Fatalf("Ensure(unknown) err = %v, want the fetch failure", err)
	}
}

func TestShallowFetchRef(t *testing.T) {
	origin := newUpstream(t)
	origin.git("switch", "--quiet", "-c", "candidate")
	origin.commit("one")
	candidate := origin.commit("two")
	repo := origin.clone()

	if err := repo.Origin().FetchRef(t.Context(), candidate); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.Refs().Commit(t.Context(), candidate); err != nil || got != candidate {
		t.Fatalf("Commit(candidate) = %s, %v", got, err)
	}
	if parents, err := repo.Refs().Parents(t.Context(), candidate); err != nil || len(parents) != 0 {
		t.Fatalf("shallow fetch brought history: parents %v, %v", parents, err)
	}
}

func TestAncestryAndParents(t *testing.T) {
	origin := newUpstream(t)
	base := origin.git("rev-parse", "HEAD")
	origin.git("switch", "--quiet", "-c", "side")
	side := emptyCommit(origin, "side")
	origin.git("switch", "--quiet", "main")
	mainTip := emptyCommit(origin, "main")
	origin.git("merge", "--quiet", "--no-ff", "side", "-m", "merge")
	merge := origin.git("rev-parse", "HEAD")
	refs := origin.local().Refs()

	cases := []struct {
		ancestor, commit string
		want             bool
	}{
		{base, merge, true},
		{side, merge, true},
		{merge, merge, true},
		{side, mainTip, false},
		{merge, base, false},
	}
	for _, c := range cases {
		if got, err := refs.IsAncestor(t.Context(), c.ancestor, c.commit); err != nil || got != c.want {
			t.Errorf("IsAncestor(%.7s, %.7s) = %v, %v; want %v", c.ancestor, c.commit, got, err, c.want)
		}
	}
	if _, err := refs.IsAncestor(t.Context(), "0123456789012345678901234567890123456789", merge); err == nil {
		t.Error("IsAncestor with an unknown commit did not fail")
	}

	parents, err := refs.Parents(t.Context(), merge)
	if err != nil || !slices.Equal(parents, []string{mainTip, side}) {
		t.Fatalf("Parents(merge) = %v, %v; want [main side]", parents, err)
	}
	if parents, err := refs.Parents(t.Context(), side); err != nil || !slices.Equal(parents, []string{base}) {
		t.Fatalf("Parents(side) = %v, %v; want [base]", parents, err)
	}
	if short, err := refs.Abbreviate(t.Context(), merge, 12); err != nil || short != merge[:12] {
		t.Fatalf("Abbreviate = %s, %v; want %s", short, err, merge[:12])
	}
}

// emptyCommit commits nothing with message, so diverging branches merge
// cleanly, and returns the commit.
func emptyCommit(origin upstream, message string) string {
	origin.git("commit", "--quiet", "--allow-empty", "-m", message)
	return origin.git("rev-parse", "HEAD")
}

func TestContainsReadsTheCommitsTree(t *testing.T) {
	origin := newUpstream(t)
	before := origin.git("rev-parse", "HEAD")
	if err := os.MkdirAll(filepath.Join(origin.dir, "backend", "cmd", "infra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(origin.dir, "backend", "cmd", "infra", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	origin.git("add", "backend")
	origin.git("commit", "--quiet", "-m", "infra")
	after := origin.git("rev-parse", "HEAD")
	refs := origin.local().Refs()

	cases := []struct {
		commit, path string
		want         bool
	}{
		{after, "backend/cmd/infra/main.go", true},
		{after, "backend/cmd/infra", true},
		{after, "backend/cmd/infra/missing.go", false},
		{after, "cmd/infra/main.go", false},
		{before, "backend/cmd/infra/main.go", false},
	}
	for _, c := range cases {
		if got, err := refs.Contains(t.Context(), c.commit, c.path); err != nil || got != c.want {
			t.Errorf("Contains(%.7s, %s) = %v, %v; want %v", c.commit, c.path, got, err, c.want)
		}
	}
	var failure *Error
	if _, err := refs.Contains(t.Context(), "0123456789012345678901234567890123456789", "source.txt"); !errors.As(err, &failure) {
		t.Fatalf("Contains(unknown commit) err = %v, want the git failure", err)
	}
}
