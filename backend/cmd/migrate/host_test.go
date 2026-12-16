package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	coreversion "github.com/futrx-com/remote.futrx.com/internal/core/version"
)

func releaseFolder(files fstest.MapFS, release, id string, scripts map[string]string) {
	dir := "releases/" + release + "/"
	files[dir+"meta.json"] = &fstest.MapFile{Data: []byte(`{"id":"` + id + `"}`)}
	for name, body := range scripts {
		files[dir+name] = &fstest.MapFile{Data: []byte(body)}
	}
}

func TestCatalogSeparatesHostAndWorkspaceScripts(t *testing.T) {
	files := fstest.MapFS{}
	releaseFolder(files, "1.1.0", "workspace-only", map[string]string{"migrate.sh": "w1"})
	releaseFolder(files, "1.2.0", "host-only", map[string]string{"host.sh": "h2"})
	releaseFolder(files, "1.3.0", "both", map[string]string{"migrate.sh": "w3", "host.sh": "h3"})
	releaseFolder(files, "2.0.0", "future", map[string]string{"host.sh": "h4"})

	target, _ := coreversion.ParseRelease("1.3.2")
	got, err := catalog(files, target)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range got {
		ids = append(ids, m.id+":"+m.script+":"+m.host)
	}
	if want := []string{"workspace-only:w1:", "host-only::h2", "both:w3:h3"}; !slices.Equal(ids, want) {
		t.Fatalf("selected %v, want %v", ids, want)
	}
	all, err := catalog(files, nil)
	if err != nil || len(all) != 4 || all[3].id != "future" {
		t.Fatalf("a nil target must select every folder in order: %+v %v", all, err)
	}
}

func TestCatalogRejectsMisplacedScripts(t *testing.T) {
	for name, scripts := range map[string]map[string]string{
		"empty folder":       {},
		"host.sh in a patch": {"host.sh": "h"},
	} {
		t.Run(name, func(t *testing.T) {
			files := fstest.MapFS{}
			release := "1.0.0"
			if name == "host.sh in a patch" {
				release = "1.0.1"
			}
			releaseFolder(files, release, "bad", scripts)
			if _, err := catalog(files, nil); err == nil {
				t.Fatal("catalog accepted an invalid release folder")
			}
		})
	}
}

func TestShippedReleaseFoldersAreValid(t *testing.T) {
	if _, err := catalog(releases, nil); err != nil {
		t.Fatal(err)
	}
}

func TestHostRunnerAppliesEachScriptOnceInOrder(t *testing.T) {
	dataDir := t.TempDir()
	var calls []string
	fail := true
	run := func(_ context.Context, script string, env []string) error {
		if !slices.Contains(env, "DATA_DIR="+dataDir) {
			t.Fatalf("host script environment %v lacks DATA_DIR", env)
		}
		calls = append(calls, script)
		if fail && script == "second" {
			return errors.New("exit 1")
		}
		return nil
	}
	runner := func(target string) *HostRunner {
		t.Helper()
		r, err := newHostRunner(run, target, dataDir, false)
		if err != nil {
			t.Fatal(err)
		}
		r.migrations = []migration{
			{release: coreversion.Release{1, 0, 0}, id: "first", host: "first"},
			{release: coreversion.Release{1, 1, 0}, id: "second", host: "second"},
		}
		return r
	}

	if err := runner("1.1.0").Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "second") {
		t.Fatalf("a failed script must stop the run and name itself: %v", err)
	}
	fail = false
	for range 2 {
		if err := runner("").Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"first", "second", "second"}; !slices.Equal(calls, want) {
		t.Fatalf("calls = %v, want %v: a receipt must stop a script from running twice", calls, want)
	}
	for _, id := range []string{"first", "second"} {
		if _, err := os.Stat(filepath.Join(dataDir, "host-migrations", id+".done")); err != nil {
			t.Fatalf("missing receipt for %s: %v", id, err)
		}
	}
}

func TestMiniMaxRunsOnlyInItsReleaseOfflinePhase(t *testing.T) {
	for _, tc := range []struct {
		version string
		offline bool
		want    bool
	}{
		{"0.43.3", true, false},
		{"0.44.0", false, false},
		{"0.44.0", true, true},
		{"", true, true},
	} {
		r, err := newHostRunner(nil, tc.version, t.TempDir(), tc.offline)
		if err != nil {
			t.Fatal(err)
		}
		selected := slices.ContainsFunc(r.migrations, func(m migration) bool { return m.id == "minimax-to-withcodex" })
		if selected != tc.want {
			t.Errorf("version=%q offline=%t: selected=%t, want %t", tc.version, tc.offline, selected, tc.want)
		}
	}
}

func TestHostRunnerSkipsWorkspaceOnlyFolders(t *testing.T) {
	r, err := newHostRunner(nil, "", t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range r.migrations {
		if m.host == "" {
			t.Fatalf("host runner selected %s, which has no host.sh", m.id)
		}
	}
	w, err := newRunner(nil, "9.9.9", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range w.migrations {
		if m.script == "" {
			t.Fatalf("workspace runner selected %s, which has no migrate.sh", m.id)
		}
	}
}

func TestPrecompiledApplicationsRunOnceDuringOfflineUpgrade(t *testing.T) {
	dir := t.TempDir()
	const id = "precompiled-applications"
	// Isolate this release from the unrelated MiniMax migration.
	if err := os.Mkdir(filepath.Join(dir, "host-migrations"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "host-migrations", "minimax-to-withcodex.done"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	run := func(_ context.Context, script string, env []string) error {
		if !strings.Contains(script, "./cmd/migrate/releases/0.50.0") || !slices.Contains(env, "DATA_DIR="+dir) {
			t.Fatal(script, env)
		}
		calls++
		if calls == 1 {
			return errors.New("unavailable")
		}
		return nil
	}
	for _, tc := range []struct {
		version       string
		offline, want bool
	}{{"0.49.9", true, false}, {"0.50.0", false, false}, {"0.50.0", true, true}, {"", true, true}} {
		r, err := newHostRunner(run, tc.version, dir, tc.offline)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(r.migrations, func(m migration) bool { return m.id == id }) != tc.want {
			t.Fatal(tc)
		}
		if !tc.want {
			continue
		}
		// This retry test exercises only the application step.
		r.migrations = slices.DeleteFunc(r.migrations, func(m migration) bool { return m.id != id })
		if calls == 0 {
			if err := r.Apply(t.Context()); err == nil {
				t.Fatal("failed migration marked complete")
			}
		}
		if err := r.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("expected one failure and one success, got %d calls", calls)
	}
}

func TestLegacyChatTokensStartAt051AndKeepTheirReceipt(t *testing.T) {
	dir := t.TempDir()
	receipts := filepath.Join(dir, "host-migrations")
	if err := os.Mkdir(receipts, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"minimax-to-withcodex", "precompiled-applications"} {
		if err := os.WriteFile(filepath.Join(receipts, name+".done"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	run := func(_ context.Context, script string, env []string) error {
		if !strings.Contains(script, "./cmd/migrate/releases/0.51.0 --apply") {
			t.Fatal(script)
		}
		calls++
		return nil
	}
	for _, tc := range []struct {
		version  string
		offline  bool
		selected bool
		calls    int
	}{
		{"0.50.0", true, false, 0},
		{"0.50.9", true, false, 0},
		{"0.51.0", false, false, 0},
		{"0.51.0", true, true, 1},
		{"0.51.1", true, true, 1},
		{"", true, true, 1},
	} {
		r, err := newHostRunner(run, tc.version, dir, tc.offline)
		if err != nil {
			t.Fatal(err)
		}
		selected := slices.ContainsFunc(r.migrations, func(m migration) bool { return m.id == "legacy-chat-tokens" })
		if selected != tc.selected {
			t.Fatalf("target %q offline=%t selected=%t", tc.version, tc.offline, selected)
		}
		if !tc.offline {
			continue
		}
		if err := r.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
		if calls != tc.calls {
			t.Fatalf("after upgrading to %q ran cleanup %d times, want %d", tc.version, calls, tc.calls)
		}
	}
	if _, err := os.Stat(filepath.Join(receipts, "legacy-chat-tokens.done")); err != nil {
		t.Fatal(err)
	}
}
