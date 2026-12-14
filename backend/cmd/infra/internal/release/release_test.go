package release

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

func TestUpdateKind(t *testing.T) {
	cases := []struct{ current, target, want string }{
		{"0.3.1", "0.3.2", KindApplication},
		{"0.3.1", "0.3.1.1", KindApplication},
		{"v0.3.1", "v0.3.2", KindApplication},
		{"0.3.1", "0.4.0", KindInfrastructure},
		{"0.3.1", "0.4.2", KindInfrastructure},
		{"0.4.0", "0.4.2", KindApplication},
		{"1.9.5", "2.0.0", KindInfrastructure},
		{"0.3", "0.3.1", KindInfrastructure},
		{"dev", "0.3.2", KindInfrastructure},
		{"0.3.1", "candidate", KindInfrastructure},
	}
	for _, c := range cases {
		if got := UpdateKind(c.current, c.target); got != c.want {
			t.Errorf("%s -> %s = %s, want %s", c.current, c.target, got, c.want)
		}
	}
}

func TestTrain(t *testing.T) {
	cases := map[string]string{"0.3.1": "0.3", "v1.20.3.4": "1.20", "0.3": "", "vv1.2.3": "", "1.2.x": "", "": ""}
	for version, want := range cases {
		got, ok := Train(version)
		if got != want || ok != (want != "") {
			t.Errorf("Train(%q) = %q, %v; want %q", version, got, ok, want)
		}
	}
}

func TestHighest(t *testing.T) {
	cases := []struct {
		tags []string
		want string
	}{
		{[]string{"1.2.3", "v2.0.0", "v10.0.0", "10.0.0", "9.9"}, "10.0.0"},
		{[]string{"v10.0.0", "10.0.0"}, "10.0.0"},
		{[]string{"1.2.3", "1.2.3.1", "1.2.10"}, "1.2.10"},
		{[]string{"1.2.3", "1.2.3.1"}, "1.2.3.1"},
		{[]string{"9.9", "candidate"}, ""},
	}
	for _, c := range cases {
		got, ok := Highest(c.tags)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("Highest(%v) = %q, %v; want %q", c.tags, got, ok, c.want)
		}
	}
}

func TestBuildVersion(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	gitRun(t, repo, "commit", "--quiet", "--allow-empty", "-m", "release")
	releaseCommit := gitOut(t, repo, "rev-parse", "HEAD")
	gitRun(t, repo, "tag", "1.2.3")
	gitRun(t, repo, "tag", "-a", "1.2.4", "-m", "1.2.4")
	gitRun(t, repo, "tag", "9.9")
	g := Checkout{Repo: git.Open(host.Exec{}, repo)}

	expectVersion(t, g, "1.2.3", "1.2.3", "selected tag was not preserved when two releases share a commit")
	expectVersion(t, g, "1.2.4", "1.2.4", "selected annotated tag was not preserved")
	expectVersion(t, g, "", "1.2.4", "exact checkout did not select its highest complete release tag")

	gitRun(t, repo, "commit", "--quiet", "--allow-empty", "-m", "next")
	gitRun(t, repo, "tag", "1.3.0")
	if latest, ok, err := g.LatestTag(ctx); err != nil || !ok || latest != "1.3.0" {
		t.Fatalf("latest release = %q, %v, %v; want 1.3.0", latest, ok, err)
	}

	gitRun(t, repo, "commit", "--quiet", "--allow-empty", "-m", "candidate")
	candidate := gitOut(t, repo, "rev-parse", "HEAD")
	expectVersion(t, g, candidate, "qa-1.3.0-"+candidate[:12], "candidate was not stamped with its release baseline and short SHA")
	expectVersion(t, g, "", "dev", "untagged developer checkout did not receive the dev label")
	if _, err := g.BuildVersion(ctx, "1.3.0"); !errors.Is(err, ErrRefMismatch) {
		t.Fatalf("release tag not at HEAD: err = %v, want ErrRefMismatch", err)
	}

	gitRun(t, repo, "reset", "--hard", "--quiet", releaseCommit)
	if _, err := g.BuildVersion(ctx, candidate); !errors.Is(err, ErrRefMismatch) {
		t.Fatalf("candidate not at HEAD: err = %v, want ErrRefMismatch", err)
	}

	gitRun(t, repo, "tag", "v2.0.0")
	gitRun(t, repo, "tag", "v10.0.0")
	gitRun(t, repo, "tag", "10.0.0")
	if latest, _, _ := g.LatestTag(ctx); latest != "10.0.0" {
		t.Fatalf("mixed v-prefixed tags: latest = %q, want 10.0.0", latest)
	}
}

func TestBuildVersionCandidateWithoutRelease(t *testing.T) {
	repo := newRepo(t)
	gitRun(t, repo, "commit", "--quiet", "--allow-empty", "-m", "candidate")
	sha := gitOut(t, repo, "rev-parse", "HEAD")
	expectVersion(t, Checkout{Repo: git.Open(host.Exec{}, repo)}, sha, "qa-"+sha[:12], "candidate without a release lost the qa-prefixed SHA fallback")
}

func TestBuildVersionCandidateAfterMergedRelease(t *testing.T) {
	repo := newRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "source.txt"), []byte("root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, "add", "source.txt")
	gitRun(t, repo, "commit", "--quiet", "-m", "root")
	gitRun(t, repo, "tag", "2.0.0")
	main := gitOut(t, repo, "branch", "--show-current")
	gitRun(t, repo, "branch", "qa")
	gitRun(t, repo, "switch", "--quiet", "qa")
	gitRun(t, repo, "commit", "--quiet", "--allow-empty", "-m", "released-qa")
	gitRun(t, repo, "switch", "--quiet", main)
	gitRun(t, repo, "merge", "--quiet", "--no-ff", "qa", "-m", "release")
	gitRun(t, repo, "tag", "2.1.0")
	gitRun(t, repo, "switch", "--quiet", "qa")
	gitRun(t, repo, "commit", "--quiet", "--allow-empty", "-m", "candidate")
	sha := gitOut(t, repo, "rev-parse", "HEAD")
	expectVersion(t, Checkout{Repo: git.Open(host.Exec{}, repo)}, sha, "qa-2.1.0-"+sha[:12], "candidate did not inherit the release tag attached to its QA merge")
}

func expectVersion(t *testing.T, g Checkout, selected, want, message string) {
	t.Helper()
	got, err := g.BuildVersion(context.Background(), selected)
	if err != nil || got != want {
		t.Fatalf("%s: BuildVersion(%q) = %q, %v; want %q", message, selected, got, err, want)
	}
}

func newRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	gitRun(t, repo, "init", "--quiet")
	gitRun(t, repo, "config", "user.name", "Test")
	gitRun(t, repo, "config", "user.email", "test@example.com")
	return repo
}

func gitRun(t *testing.T, repo string, args ...string) {
	t.Helper()
	gitOut(t, repo, args...)
}

func gitOut(t *testing.T, repo string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
