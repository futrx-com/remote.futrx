package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/server"
	"github.com/futrx-com/remote.futrx.com/internal/modules/server/integration/updatecli"
)

func TestListRemoteTagsForCommitResolvesLightweightAndAnnotatedTags(t *testing.T) {
	originDir := filepath.Join(t.TempDir(), "origin.git")
	seedDir := filepath.Join(t.TempDir(), "seed")
	runGit(t, "", "init", "--bare", "--quiet", originDir)
	runGit(t, "", "init", "--quiet", seedDir)
	runGit(t, seedDir, "config", "user.name", "Update Test")
	runGit(t, seedDir, "config", "user.email", "update-test@example.invalid")
	if err := os.WriteFile(filepath.Join(seedDir, "version"), []byte("0.20.1"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, seedDir, "add", "version")
	runGit(t, seedDir, "commit", "--quiet", "-m", "0.20.1")
	oldCommit := runGit(t, seedDir, "rev-parse", "HEAD")
	runGit(t, seedDir, "tag", "0.20.1")
	runGit(t, seedDir, "tag", "-a", "0.20.1.1", "-m", "release alias")
	if err := os.WriteFile(filepath.Join(seedDir, "version"), []byte("0.20.4"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, seedDir, "commit", "--quiet", "-am", "0.20.4")
	runGit(t, seedDir, "tag", "0.20.4")
	runGit(t, seedDir, "remote", "add", "origin", originDir)
	runGit(t, seedDir, "push", "--quiet", "origin", "HEAD", "--tags")

	tags, err := updatecli.New().ListRemoteTagsForCommit(context.Background(), seedDir, oldCommit[:7])
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(tags, ","), "0.20.1,0.20.1.1"; got != want {
		t.Fatalf("matching tags = %q, want %q", got, want)
	}
}

func TestReadReleaseNotesFetchesExactTagWithoutChangingCheckout(t *testing.T) {
	originDir := filepath.Join(t.TempDir(), "origin.git")
	seedDir := filepath.Join(t.TempDir(), "seed")
	installDir := filepath.Join(t.TempDir(), "install")
	runGit(t, "", "init", "--bare", "--quiet", originDir)
	runGit(t, originDir, "symbolic-ref", "HEAD", "refs/heads/main")
	runGit(t, "", "init", "--quiet", seedDir)
	runGit(t, seedDir, "config", "user.name", "Update Test")
	runGit(t, seedDir, "config", "user.email", "update-test@example.invalid")
	runGit(t, seedDir, "commit", "--allow-empty", "--quiet", "-m", "0.25.0")
	runGit(t, seedDir, "tag", "0.25.0")
	runGit(t, seedDir, "remote", "add", "origin", originDir)
	runGit(t, seedDir, "push", "--quiet", "origin", "HEAD:refs/heads/main", "--tags")
	runGit(t, "", "clone", "--quiet", originDir, installDir)
	runGit(t, installDir, "fetch", "--quiet", "origin", "main")
	// A branch with the same short name must not supply the release notes.
	runGit(t, installDir, "branch", "0.25.1")
	head := runGit(t, installDir, "rev-parse", "HEAD")
	fetchHead, err := os.ReadFile(filepath.Join(installDir, ".git", "FETCH_HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	localFile := filepath.Join(installDir, "local-change")
	if err := os.WriteFile(localFile, []byte("staged"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, installDir, "add", "local-change")
	if err := os.WriteFile(localFile, []byte("unstaged"), 0o644); err != nil {
		t.Fatal(err)
	}
	staged := runGit(t, installDir, "diff", "--cached")
	unstaged := runGit(t, installDir, "diff")
	notes := "## Fixes\n\n- Preserve project files.\n- Keep updates reliable."
	runGit(t, seedDir, "commit", "--allow-empty", "--quiet", "-m", "0.25.1", "-m", notes)
	runGit(t, seedDir, "tag", "0.25.1")
	runGit(t, seedDir, "tag", "-a", "0.25.2", "-m", "Tag annotation is not the release commit body")
	runGit(t, seedDir, "tag", "0.25.3")
	runGit(t, seedDir, "push", "--quiet", "origin", "HEAD:refs/heads/main", "--tags")

	for _, tag := range []string{"0.25.1", "0.25.2"} {
		got, err := updatecli.New().ReadReleaseNotes(context.Background(), installDir, tag)
		if err != nil || got != notes {
			t.Fatalf("%s notes = %q, error = %v", tag, got, err)
		}
	}
	if err := exec.Command("git", "-C", installDir, "rev-parse", "--verify", "--quiet", "refs/tags/0.25.3").Run(); err == nil {
		t.Fatal("fetched an unrelated release tag")
	}
	if runGit(t, installDir, "rev-parse", "HEAD") != head || runGit(t, installDir, "diff", "--cached") != staged || runGit(t, installDir, "diff") != unstaged {
		t.Fatal("reading notes changed the checkout or index")
	}
	afterFetchHead, err := os.ReadFile(filepath.Join(installDir, ".git", "FETCH_HEAD"))
	if err != nil || string(afterFetchHead) != string(fetchHead) {
		t.Fatal("reading notes replaced FETCH_HEAD")
	}

	// Already fetched notes and releases without notes remain readable offline.
	runGit(t, installDir, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "unreachable"))
	for tag, want := range map[string]string{"0.25.0": "", "0.25.1": notes} {
		got, err := updatecli.New().ReadReleaseNotes(context.Background(), installDir, tag)
		if err != nil || got != want {
			t.Fatalf("offline %s notes = %q, error = %v", tag, got, err)
		}
	}
	if _, err := updatecli.New().ReadReleaseNotes(context.Background(), installDir, "0.99.0"); err == nil {
		t.Fatal("unavailable release was reported as having empty notes")
	}
}

func TestStartUpdaterRunsTheInstalledInfraToolForApplications(t *testing.T) {
	installDir := t.TempDir()
	backendDir := filepath.Join(installDir, "backend")
	if err := os.Mkdir(backendDir, 0o755); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(installDir, "selected")
	contents := "#!/usr/bin/env bash\nprintf '%s|%s|%s' \"$*\" \"$FUTRX_INSTALL_DIR\" \"$FUTRX_UPDATE_PROGRESS_PATH\" > \"$MARKER_PATH\"\n"
	if err := os.WriteFile(filepath.Join(backendDir, "remote-infra"), []byte(contents), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MARKER_PATH", markerPath)

	donePath := filepath.Join(installDir, "done.json")
	progressPath := filepath.Join(installDir, "progress.json")
	if _, err := updatecli.New().StartUpdater(applicationLaunch(installDir, donePath, progressPath)); err != nil {
		t.Fatal(err)
	}
	waitForDone(t, donePath)

	selected, err := os.ReadFile(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	want := "update --kind=application --ref=0.4.2|" + installDir + "|" + progressPath
	if got := string(selected); got != want {
		t.Fatalf("application updater ran %q, want %q", got, want)
	}
}

func TestStartUpdaterReportsAMissingInfraTool(t *testing.T) {
	installDir := t.TempDir()
	donePath := filepath.Join(installDir, "done.json")
	launch := applicationLaunch(installDir, donePath, filepath.Join(installDir, "progress.json"))
	if _, err := updatecli.New().StartUpdater(launch); err != nil {
		t.Fatal(err)
	}
	if code := waitForExit(t, donePath); code == 0 {
		t.Fatal("an application update without backend/remote-infra succeeded")
	}
	log, err := os.ReadFile(launch.LogPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "backend/remote-infra is missing or not executable; run infra/update.sh") {
		t.Fatalf("log = %q", log)
	}
}

// applicationLaunch is an application update to 0.4.2 of installDir.
func applicationLaunch(installDir, donePath, progressPath string) server.UpdaterLaunch {
	return server.UpdaterLaunch{
		InstallDir:   installDir,
		Target:       "0.4.2",
		Kind:         server.UpdateKindApplication,
		LogPath:      filepath.Join(installDir, "run.log"),
		DonePath:     donePath,
		ProgressPath: progressPath,
	}
}

func TestStartUpdaterPreselectsInfrastructureRelease(t *testing.T) {
	originDir := filepath.Join(t.TempDir(), "origin.git")
	seedDir := filepath.Join(t.TempDir(), "seed")
	installDir := filepath.Join(t.TempDir(), "install")
	runGit(t, "", "init", "--bare", "--quiet", originDir)
	runGit(t, originDir, "symbolic-ref", "HEAD", "refs/heads/main")
	runGit(t, "", "init", "--quiet", seedDir)
	runGit(t, seedDir, "config", "user.name", "Update Test")
	runGit(t, seedDir, "config", "user.email", "update-test@example.invalid")

	infraDir := filepath.Join(seedDir, "infra")
	if err := os.Mkdir(infraDir, 0o755); err != nil {
		t.Fatal(err)
	}
	staleScript := "#!/usr/bin/env bash\necho stale updater executed >&2\nexit 91\n"
	if err := os.WriteFile(filepath.Join(infraDir, "update.sh"), []byte(staleScript), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, seedDir, "add", "infra/update.sh")
	runGit(t, seedDir, "commit", "--quiet", "-m", "stale updater")
	runGit(t, seedDir, "tag", "0.16.0")
	runGit(t, seedDir, "remote", "add", "origin", originDir)
	runGit(t, seedDir, "push", "--quiet", "origin", "HEAD:refs/heads/main", "--tags")
	runGit(t, "", "clone", "--quiet", "--branch", "main", originDir, installDir)

	markerPath := filepath.Join(installDir, "selected")
	targetScript := "#!/usr/bin/env bash\nprintf '%s:%s:%s:%s:%s' 'target' \"$1\" \"$FUTRX_UPDATE_REEXECED\" \"$FUTRX_INSTALL_DIR\" \"$FUTRX_LEGACY_INSTALL_DIR\" > \"$MARKER_PATH\"\n"
	if err := os.WriteFile(filepath.Join(infraDir, "update.sh"), []byte(targetScript), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, seedDir, "add", "infra/update.sh")
	runGit(t, seedDir, "commit", "--quiet", "-m", "fixed updater")
	targetCommit := runGit(t, seedDir, "rev-parse", "HEAD")
	runGit(t, seedDir, "tag", "0.16.2")
	runGit(t, seedDir, "push", "--quiet", "origin", "HEAD:refs/heads/main", "--tags")
	t.Setenv("MARKER_PATH", markerPath)

	logPath := filepath.Join(installDir, "run.log")
	donePath := filepath.Join(installDir, "done.json")
	progressPath := filepath.Join(installDir, "progress.json")
	if _, err := updatecli.New().StartUpdater(server.UpdaterLaunch{
		InstallDir:   installDir,
		Target:       "0.16.2",
		Kind:         server.UpdateKindInfrastructure,
		LogPath:      logPath,
		DonePath:     donePath,
		ProgressPath: progressPath,
	}); err != nil {
		t.Fatal(err)
	}
	waitForDone(t, donePath)

	selected, err := os.ReadFile(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	want := "target:--ref=0.16.2:1:" + installDir + ":/opt/remote.futrx.dev"
	if got := string(selected); got != want {
		t.Fatalf("selected updater state = %q, want %q", got, want)
	}
	if got := runGit(t, installDir, "rev-parse", "HEAD"); got != targetCommit {
		t.Fatalf("selected checkout = %s, want %s", got, targetCommit)
	}
}

func TestStartUpdaterRejectsUnknownKind(t *testing.T) {
	dir := t.TempDir()
	if _, err := updatecli.New().StartUpdater(server.UpdaterLaunch{
		InstallDir:   dir,
		Target:       "0.4.2",
		Kind:         "surprise",
		LogPath:      filepath.Join(dir, "log"),
		DonePath:     filepath.Join(dir, "done"),
		ProgressPath: filepath.Join(dir, "progress"),
	}); err == nil {
		t.Fatal("StartUpdater accepted an unknown update kind")
	}
}

func waitForDone(t *testing.T, path string) {
	t.Helper()
	if code := waitForExit(t, path); code != 0 {
		t.Fatalf("updater exited with %d", code)
	}
}

// waitForExit waits for the done marker at path and returns its exit code.
func waitForExit(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil {
			var done struct {
				ExitCode int `json:"exitCode"`
			}
			if err := json.Unmarshal(data, &done); err != nil {
				t.Fatal(err)
			}
			return done.ExitCode
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
	return 0
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestListRemoteTagsListsEachTagOnce(t *testing.T) {
	originDir := filepath.Join(t.TempDir(), "origin.git")
	seedDir := filepath.Join(t.TempDir(), "seed")
	runGit(t, "", "init", "--bare", "--quiet", originDir)
	runGit(t, "", "init", "--quiet", seedDir)
	runGit(t, seedDir, "config", "user.name", "Update Test")
	runGit(t, seedDir, "config", "user.email", "update-test@example.invalid")
	runGit(t, seedDir, "commit", "--allow-empty", "--quiet", "-m", "0.20.1")
	runGit(t, seedDir, "tag", "0.20.1")
	runGit(t, seedDir, "tag", "-a", "0.20.1.1", "-m", "release alias")
	runGit(t, seedDir, "commit", "--allow-empty", "--quiet", "-m", "0.20.4")
	runGit(t, seedDir, "tag", "-a", "0.20.4", "-m", "annotated release")
	runGit(t, seedDir, "remote", "add", "origin", originDir)
	runGit(t, seedDir, "push", "--quiet", "origin", "HEAD", "--tags")

	tags, err := updatecli.New().ListRemoteTags(context.Background(), seedDir)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(tags)
	if got, want := strings.Join(tags, ","), "0.20.1,0.20.1.1,0.20.4"; got != want {
		t.Fatalf("tags = %q, want %q with annotated tags listed once", got, want)
	}
}

func TestListingTagsReportsGitFailures(t *testing.T) {
	client := updatecli.New()
	list := map[string]func(installDir string) error{
		"ListRemoteTags": func(installDir string) error {
			_, err := client.ListRemoteTags(context.Background(), installDir)
			return err
		},
		"ListRemoteTagsForCommit": func(installDir string) error {
			_, err := client.ListRemoteTagsForCommit(context.Background(), installDir, "42989fe")
			return err
		},
	}

	// A checkout without an origin remote: git's own message is reported.
	noOrigin := filepath.Join(t.TempDir(), "checkout")
	runGit(t, "", "init", "--quiet", noOrigin)
	for name, call := range list {
		if err := call(noOrigin); err == nil || !strings.HasPrefix(err.Error(), "git ls-remote: ") || !strings.Contains(err.Error(), "origin") {
			t.Errorf("%s without origin = %v, want git's message", name, err)
		}
	}

	// A host without git.
	t.Setenv("PATH", t.TempDir())
	for name, call := range list {
		if err := call(noOrigin); !errors.Is(err, exec.ErrNotFound) || !strings.HasPrefix(err.Error(), "git ls-remote: ") {
			t.Errorf("%s without git = %v, want git not found", name, err)
		}
	}
}

// TestListRemoteTagsForCommitRejectsAnAmbiguousPrefix runs the client
// against a fake git whose origin has two tagged commits sharing a short
// hash: the prefix cannot establish a baseline, while the full hash can.
func TestListRemoteTagsForCommitRejectsAnAmbiguousPrefix(t *testing.T) {
	first := "1234567" + strings.Repeat("a", 33)
	second := "1234567" + strings.Repeat("b", 33)
	binDir := t.TempDir()
	script := "#!/bin/sh\nprintf '" + first + "\\trefs/tags/0.1.0\\n" + second + "\\trefs/tags/0.2.0\\n'\n"
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	client := updatecli.New()

	if _, err := client.ListRemoteTagsForCommit(context.Background(), t.TempDir(), "1234567"); err == nil ||
		!strings.Contains(err.Error(), "matches multiple tagged commits") {
		t.Fatalf("ambiguous prefix = %v, want an ambiguity error", err)
	}
	tags, err := client.ListRemoteTagsForCommit(context.Background(), t.TempDir(), second)
	if err != nil || strings.Join(tags, ",") != "0.2.0" {
		t.Fatalf("full hash = %v, %v, want [0.2.0]", tags, err)
	}
}

func TestProcessAlive(t *testing.T) {
	finished := exec.Command("true")
	if err := finished.Run(); err != nil {
		t.Fatal(err)
	}
	client := updatecli.New()
	for _, test := range []struct {
		name string
		pid  int
		want bool
	}{
		{"this process", os.Getpid(), true},
		// Signalling init is refused to an unprivileged backend, yet it is alive.
		{"another user's process", 1, true},
		{"an updater that has exited", finished.Process.Pid, false},
		{"no PID recorded", 0, false},
		{"a negative PID", -1, false},
	} {
		if got := client.ProcessAlive(test.pid); got != test.want {
			t.Errorf("%s (%d): alive = %v, want %v", test.name, test.pid, got, test.want)
		}
	}
}

func TestStartUpdaterReportsLaunchFailures(t *testing.T) {
	launch := func(dir string) server.UpdaterLaunch {
		return server.UpdaterLaunch{
			InstallDir:   dir,
			Target:       "0.4.2",
			Kind:         server.UpdateKindApplication,
			LogPath:      filepath.Join(dir, "run.log"),
			DonePath:     filepath.Join(dir, "done.json"),
			ProgressPath: filepath.Join(dir, "progress.json"),
		}
	}

	// The run-state folder is gone, so there is nowhere to log.
	missing := launch(filepath.Join(t.TempDir(), "missing"))
	if pid, err := updatecli.New().StartUpdater(missing); err == nil || pid != 0 {
		t.Fatalf("StartUpdater without a log folder = %d, %v, want an error", pid, err)
	}

	// The host has no bash to run the release scripts with.
	dir := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	if pid, err := updatecli.New().StartUpdater(launch(dir)); !errors.Is(err, exec.ErrNotFound) || pid != 0 {
		t.Fatalf("StartUpdater without bash = %d, %v, want bash not found", pid, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "done.json")); !os.IsNotExist(err) {
		t.Fatalf("done marker after a failed launch: %v", err)
	}
}
