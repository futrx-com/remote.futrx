package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

func TestInspect(t *testing.T) {
	hermetic(t)
	root := t.TempDir()
	plain := filepath.Join(root, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(root, "linked")
	if err := os.Mkdir(linked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, ".git"), []byte("gitdir: /elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	checkout := filepath.Join(root, "checkout")
	runGit(t, "", "init", "--quiet", checkout)

	cases := []struct {
		name string
		dir  string
		want State
	}{
		{"missing", filepath.Join(root, "missing"), Missing},
		{"plain directory", plain, NotCheckout},
		{"gitfile", linked, NotCheckout},
		{"checkout", checkout, Checkout},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Open(host.Exec{}, c.dir).Inspect()
			if err != nil || got != c.want {
				t.Fatalf("Inspect() = %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

func TestResetHard(t *testing.T) {
	origin := newUpstream(t)
	first := origin.git("rev-parse", "HEAD")
	origin.commit("second")
	repo := origin.local()
	if err := os.WriteFile(filepath.Join(origin.dir, "source.txt"), []byte("local edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := repo.ResetHard(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	if head, err := repo.Refs().Head(t.Context()); err != nil || head != first {
		t.Fatalf("HEAD = %s, %v; want %s", head, err, first)
	}
	data, err := os.ReadFile(filepath.Join(origin.dir, "source.txt"))
	if err != nil || string(data) != "initial\n" {
		t.Fatalf("worktree = %q, %v; want the first commit's content", data, err)
	}
	if err := repo.ResetHard(t.Context(), "no-such-ref"); err == nil {
		t.Fatal("reset to an unknown ref succeeded")
	}
}

// TestCommandLines pins the exact git invocations, which mirror the shell
// installer's, and checks every one runs in the checkout without prompting.
func TestCommandLines(t *testing.T) {
	const dir = "/opt/remote.futrx"
	cases := []struct {
		name string
		run  func(context.Context, Repository) error
		want string
	}{
		{"reset", func(ctx context.Context, r Repository) error { return r.ResetHard(ctx, "abc") }, "reset --hard abc"},
		{"head", func(ctx context.Context, r Repository) error { _, err := r.Refs().Head(ctx); return err }, "rev-parse --verify HEAD^{commit}"},
		{"commit", func(ctx context.Context, r Repository) error { _, err := r.Refs().Commit(ctx, "abc"); return err }, "rev-parse --verify --quiet abc^{commit}"},
		{"ancestor", func(ctx context.Context, r Repository) error {
			_, err := r.Refs().IsAncestor(ctx, "a", "b")
			return err
		}, "merge-base --is-ancestor a b"},
		{"parents", func(ctx context.Context, r Repository) error { _, err := r.Refs().Parents(ctx, "abc"); return err }, "rev-list --parents -n 1 abc"},
		{"abbreviate", func(ctx context.Context, r Repository) error {
			_, err := r.Refs().Abbreviate(ctx, "abc", 12)
			return err
		}, "rev-parse --short=12 abc"},
		{"tag commit", func(ctx context.Context, r Repository) error { _, err := r.Tags().Commit(ctx, "1.2.3"); return err }, "rev-parse --verify --quiet refs/tags/1.2.3^{commit}"},
		{"list tags", func(ctx context.Context, r Repository) error {
			_, err := r.Tags().List(ctx, "[0-9]*", "v[0-9]*")
			return err
		}, "tag --list [0-9]* v[0-9]*"},
		{"tags at", func(ctx context.Context, r Repository) error {
			_, err := r.Tags().PointingAt(ctx, "abc", "[0-9]*")
			return err
		}, "tag --points-at abc --list [0-9]*"},
		{"describe", func(ctx context.Context, r Repository) error {
			_, err := r.Tags().Nearest(ctx, "HEAD", "[0-9]*", "v[0-9]*")
			return err
		}, "describe --tags --abbrev=0 --match [0-9]* --match v[0-9]* HEAD"},
		{"fetch tags", func(ctx context.Context, r Repository) error { return r.Origin().FetchTags(ctx) }, "fetch --quiet --tags --prune --prune-tags origin"},
		{"fetch ref", func(ctx context.Context, r Repository) error { return r.Origin().FetchRef(ctx, "abc") }, "fetch --quiet --depth=1 origin abc"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			runner := hosttest.New(t)
			runner.On("git ").Return("abc")
			if err := c.run(t.Context(), Open(runner, dir)); err != nil {
				t.Fatal(err)
			}
			commands := runner.Commands()
			if len(commands) != 1 {
				t.Fatalf("ran %v, want one command", runner.Calls())
			}
			if got, want := commands[0].String(), "git -C "+dir+" "+c.want; got != want {
				t.Fatalf("ran %q\nwant %q", got, want)
			}
			if !slices.Contains(commands[0].Env, "GIT_TERMINAL_PROMPT=0") {
				t.Fatalf("env = %v, want GIT_TERMINAL_PROMPT=0", commands[0].Env)
			}
		})
	}
}

func TestCancelledCommandMatchesContextError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	runner := hosttest.New(t)
	runner.On("git ").Do(func(host.Command) (string, error) { return "", errors.New("signal: killed") })
	err := Open(runner, "/repo").Origin().FetchTags(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
