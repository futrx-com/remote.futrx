package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// hermeticEnv isolates every git process in these tests, including the ones
// the package under test starts, from the machine's git configuration.
var hermeticEnv = map[string]string{
	"GIT_CONFIG_GLOBAL":   os.DevNull,
	"GIT_CONFIG_NOSYSTEM": "1",
	"GIT_CONFIG_SYSTEM":   os.DevNull,
	"GIT_AUTHOR_NAME":     "Test",
	"GIT_AUTHOR_EMAIL":    "test@example.com",
	"GIT_COMMITTER_NAME":  "Test",
	"GIT_COMMITTER_EMAIL": "test@example.com",
	"GIT_CONFIG_COUNT":    "2",
	"GIT_CONFIG_KEY_0":    "init.defaultBranch",
	"GIT_CONFIG_VALUE_0":  "main",
	"GIT_CONFIG_KEY_1":    "protocol.file.allow",
	"GIT_CONFIG_VALUE_1":  "always",
}

// hermetic applies hermeticEnv for the test and skips it without git.
func hermetic(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for key, value := range hermeticEnv {
		t.Setenv(key, value)
	}
}

// upstream is an origin repository the tests publish commits and tags to.
type upstream struct {
	t   *testing.T
	dir string
}

// newUpstream creates an origin repository with one commit on main.
func newUpstream(t *testing.T) upstream {
	t.Helper()
	hermetic(t)
	u := upstream{t: t, dir: filepath.Join(t.TempDir(), "origin")}
	runGit(t, "", "init", "--quiet", u.dir)
	u.commit("initial")
	return u
}

// url is the origin's file:// URL; plain paths would ignore --depth.
func (u upstream) url() string {
	return "file://" + u.dir
}

// commit commits content to source.txt with message and returns the commit.
func (u upstream) commit(message string) string {
	u.t.Helper()
	if err := os.WriteFile(filepath.Join(u.dir, "source.txt"), []byte(message+"\n"), 0o644); err != nil {
		u.t.Fatal(err)
	}
	u.git("add", "source.txt")
	u.git("commit", "--quiet", "-m", message)
	return u.git("rev-parse", "HEAD")
}

// git runs git in the origin and returns its trimmed output.
func (u upstream) git(args ...string) string {
	u.t.Helper()
	return runGit(u.t, u.dir, args...)
}

// clone clones the origin's main branch the way the installer does.
func (u upstream) clone() Repository {
	u.t.Helper()
	dir := filepath.Join(u.t.TempDir(), "install")
	runGit(u.t, "", "clone", "--quiet", "--depth=1", "--branch", "main", "--single-branch", u.url(), dir)
	return Open(host.Exec{}, dir)
}

// fullClone clones every branch and tag of the origin.
func (u upstream) fullClone() Repository {
	u.t.Helper()
	dir := filepath.Join(u.t.TempDir(), "install")
	runGit(u.t, "", "clone", "--quiet", u.url(), dir)
	return Open(host.Exec{}, dir)
}

// local opens the origin itself as a Repository.
func (u upstream) local() Repository {
	return Open(host.Exec{}, u.dir)
}

// runGit runs git in dir (or the current directory when empty) and returns
// its trimmed output.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
