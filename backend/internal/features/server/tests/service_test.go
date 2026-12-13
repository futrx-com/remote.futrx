package tests

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/storage"
)

// check runs one Check as an administrator.
func check(t *testing.T, svc *service.Service) service.Status {
	t.Helper()
	status, err := svc.Check(context.Background(), admin)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if status.LastCheck == nil {
		t.Fatal("no check result")
	}
	return status
}

// updateAvailable reports whether a build stamped current sees remote on
// origin as an update.
func updateAvailable(t *testing.T, current, remote string) bool {
	t.Helper()
	status := check(t, newTestService(current, "/opt/x", t.TempDir(), &fakeHost{tags: []string{remote}}))
	if status.LastCheck.Error != "" {
		t.Fatalf("current=%q remote=%q: check error %q", current, remote, status.LastCheck.Error)
	}
	return status.LastCheck.UpdateAvailable
}

func TestReleaseNotesDoesNotChangeUpdateAvailability(t *testing.T) {
	host := &fakeHost{tags: []string{"0.25.1"}, notesErr: errors.New("origin unavailable")}
	svc := newTestService("0.25.0", "/opt/remote", t.TempDir(), host)
	before := check(t, svc)
	if _, err := svc.ReleaseNotes(context.Background(), admin, "0.25.1"); err == nil {
		t.Fatal("expected notes read failure")
	}
	after, err := svc.Status(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}
	if after.LastCheck != before.LastCheck || !after.LastCheck.UpdateAvailable {
		t.Fatal("notes failure changed update availability")
	}
	host.notesErr = nil
	host.notesBody = "## Fixes\n- Preserve project files."
	notes, err := svc.ReleaseNotes(context.Background(), admin, "0.25.1")
	if err != nil || notes.Tag != "0.25.1" || notes.Body != host.notesBody {
		t.Fatalf("retry notes = %+v, error = %v", notes, err)
	}
}

func TestReleaseNotesRejectsInvalidTagsBeforeReading(t *testing.T) {
	host := &fakeHost{}
	svc := newTestService("0.25.0", "/opt/remote", t.TempDir(), host)
	for _, tag := range []string{"", "main", "../main", "--help", "v0.25.1/other", "0.25.1:refs/heads/main"} {
		if _, err := svc.ReleaseNotes(context.Background(), admin, tag); !errors.Is(err, server.ErrInvalidReleaseTag) {
			t.Errorf("tag %q: error = %v", tag, err)
		}
	}
	if host.notesCalls != 0 {
		t.Fatalf("reader called %d times for invalid tags", host.notesCalls)
	}
}

// TestParseReleaseTag checks which tags are releases, and that each release
// tag means the same version as its canonical spelling, through the two
// places that parse tags: release notes and update checks.
func TestParseReleaseTag(t *testing.T) {
	cases := []struct {
		tag    string
		want   string // the canonical spelling of the parsed version
		wantOK bool
	}{
		{"0.1", "0.1", true},
		{"v0.2.3", "0.2.3", true},
		{"1", "1", true},
		{"dev", "", false},
		{"db01776", "", false},
		{"v", "", false},
		{"0.1-rc1", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		host := &fakeHost{}
		_, err := newTestService("0.1", "/opt/x", t.TempDir(), host).ReleaseNotes(context.Background(), admin, c.tag)
		if gotOK := !errors.Is(err, server.ErrInvalidReleaseTag); gotOK != c.wantOK {
			t.Errorf("release notes for %q accepted = %v, want %v", c.tag, gotOK, c.wantOK)
		}
		status := check(t, newTestService("0.0", "/opt/x", t.TempDir(), &fakeHost{tags: []string{c.tag}}))
		if gotOK := status.LastCheck.LatestTag != ""; gotOK != c.wantOK {
			t.Errorf("check treats %q as a release = %v, want %v", c.tag, gotOK, c.wantOK)
			continue
		}
		if !c.wantOK {
			continue
		}
		// Neither spelling is newer than the other, so they are equal.
		if updateAvailable(t, c.tag, c.want) || updateAvailable(t, c.want, c.tag) {
			t.Errorf("%q does not parse to %s", c.tag, c.want)
		}
	}
}

// TestCompareVersions checks version ordering through update checks: a
// release on origin is an update exactly when it is newer than the build.
func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1", "0.2", -1},
		{"0.2", "0.1", 1},
		{"0.1", "0.1", 0},
		{"0.1", "0.1.0", 0},
		{"0.1.1", "0.1", 1},
		{"1.0", "0.9.9", 1},
		{"0.10", "0.9", 1},
	}
	for _, c := range cases {
		if got := updateAvailable(t, c.a, c.b); got != (c.want < 0) {
			t.Errorf("running %q, origin %q: updateAvailable = %v, want compare = %d", c.a, c.b, got, c.want)
		}
		if got := updateAvailable(t, c.b, c.a); got != (c.want > 0) {
			t.Errorf("running %q, origin %q: updateAvailable = %v, want compare = %d", c.b, c.a, got, c.want)
		}
	}
}

// TestClassifyUpdate checks the deployment path Apply selects for each
// running build and target.
func TestClassifyUpdate(t *testing.T) {
	cases := []struct {
		name    string
		current string
		target  string
		want    server.UpdateKind
	}{
		{"patch release", "0.3.1", "0.3.2", server.UpdateKindApplication},
		{"commit after patch release", "0.3.1-12-gdb01776", "0.3.2", server.UpdateKindApplication},
		{"legacy fourth segment", "0.3.1", "0.3.1.1", server.UpdateKindApplication},
		{"minor release", "0.3.1", "0.4.0", server.UpdateKindInfrastructure},
		{"skips minor baseline", "0.3.1", "0.4.2", server.UpdateKindInfrastructure},
		{"already on minor baseline", "0.4.0", "0.4.2", server.UpdateKindApplication},
		{"major release", "1.9.5", "2.0.0", server.UpdateKindInfrastructure},
		{"legacy two-part version", "0.3", "0.3.1", server.UpdateKindInfrastructure},
		{"unstamped build", "dev", "0.3.2", server.UpdateKindInfrastructure},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base, _, _ := strings.Cut(c.current, "-")
			host := &fakeHost{checkoutTag: base, tags: []string{base, c.target}, pid: 4242, alive: true}
			if _, err := newTestService(c.current, "/opt/x", t.TempDir(), host).Apply(context.Background(), admin, c.target); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if len(host.kinds) != 1 || host.kinds[0] != string(c.want) {
				t.Fatalf("classify(%q, %q) = %v, want %q", c.current, c.target, host.kinds, c.want)
			}
		})
	}
}

func TestLatestReleaseTag(t *testing.T) {
	host := &fakeHost{tags: []string{"0.1", "v0.10", "0.9", "nightly", "db01776"}}
	if tag := check(t, newTestService("0.1", "/opt/x", t.TempDir(), host)).LastCheck.LatestTag; tag != "v0.10" {
		t.Fatalf("latest tag = %q, want v0.10", tag)
	}
	host = &fakeHost{tags: []string{"nightly"}}
	if tag := check(t, newTestService("0.1", "/opt/x", t.TempDir(), host)).LastCheck.LatestTag; tag != "" {
		t.Fatalf("latest tag (no releases) = %q, want empty", tag)
	}
}

func TestCheckComparesAgainstDescribeOutput(t *testing.T) {
	host := &fakeHost{tags: []string{"0.1", "0.2"}}
	cases := []struct {
		current string
		want    bool
	}{
		{"0.1", true},
		{"0.1-12-gdb01776", true}, // main past 0.1, release 0.2 is still newer news
		{"0.2", false},
		{"0.2-3-gabc1234", false},
		{"0.3", false},
		{"dev", false}, // unstamped build: cannot claim anything
	}
	for _, c := range cases {
		status := check(t, newTestService(c.current, "/opt/x", t.TempDir(), host))
		if status.LastCheck.UpdateAvailable != c.want {
			t.Errorf("current=%q: updateAvailable = %v, want %v",
				c.current, status.LastCheck.UpdateAvailable, c.want)
		}
		if status.LastCheck.LatestTag != "0.2" {
			t.Errorf("current=%q: latestTag = %q, want 0.2", c.current, status.LastCheck.LatestTag)
		}
		if status.LastCheck.UpdateAvailable && status.LastCheck.UpdateKind != server.UpdateKindInfrastructure {
			t.Errorf("current=%q: updateKind = %q, want infrastructure for legacy two-part tag", c.current, status.LastCheck.UpdateKind)
		}
	}
}

func TestCheckReportsApplicationUpdateWithinReleaseLine(t *testing.T) {
	host := &fakeHost{checkoutTag: "0.3.1", tags: []string{"0.3.1", "0.3.2"}}
	status := check(t, newTestService("0.3.1", "/opt/x", t.TempDir(), host))
	if status.LastCheck.UpdateKind != server.UpdateKindApplication {
		t.Fatalf("last check = %+v, want application update", status.LastCheck)
	}
}

func TestUpdateRequiresPublishedMatchingBaselines(t *testing.T) {
	for _, tc := range []struct {
		name, version, checkout string
		published               bool
	}{
		{"withdrawn tag still local", "0.44.0", "0.44.0", false},
		{"withdrawn candidate baseline", "qa-0.44.0-2abecdb69d27", "0.43.3", false},
		{"candidate on another line", "qa-0.44.0-2abecdb69d27", "0.43.3", true},
		{"unknown checkout", "0.44.0", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &fakeHost{checkoutTag: tc.checkout, tags: []string{"0.43.3", "0.44.1"}, pid: 4242, alive: true}
			if tc.published {
				host.tags = append(host.tags, "0.44.0")
			}
			svc := newTestService(tc.version, "/opt/x", t.TempDir(), host)
			last := check(t, svc).LastCheck
			if !last.UpdateAvailable || last.UpdateKind != server.UpdateKindInfrastructure {
				t.Fatalf("check = %+v, want infrastructure update", last)
			}
			if _, err := svc.Apply(context.Background(), admin, "0.44.1"); err != nil {
				t.Fatal(err)
			}
			if got := host.launches[0].Kind; got != server.UpdateKindInfrastructure {
				t.Fatalf("applied %s, want infrastructure", got)
			}
		})
	}
}

func TestRetryRechecksWithdrawnApplicationBaseline(t *testing.T) {
	host := &fakeHost{checkoutTag: "0.44.0", tags: []string{"0.44.0", "0.44.1"}, pid: 4242}
	svc := newTestService("0.44.0", "/opt/x", t.TempDir(), host)
	if _, err := svc.Apply(context.Background(), admin, "0.44.1"); err != nil {
		t.Fatal(err)
	}
	if got := host.launches[0].Kind; got != server.UpdateKindApplication {
		t.Fatalf("first attempt = %s, want application", got)
	}
	writeDone(t, host.launches[0].DonePath, 1, 1)
	host.tags = []string{"0.43.3", "0.44.1"}
	host.checkoutTag = "0.43.3"
	if _, err := svc.Apply(context.Background(), admin, "0.44.1"); err != nil {
		t.Fatal(err)
	}
	if got := host.launches[1].Kind; got != server.UpdateKindInfrastructure {
		t.Fatalf("retry = %s, want infrastructure", got)
	}
}

func TestHashStampedReleaseUsesResolvedBaselineForCheckAndApply(t *testing.T) {
	for _, test := range []struct {
		name           string
		currentVersion string
		commitQuery    string
		tags           []string
		baseline       string
		target         string
		wantKind       server.UpdateKind
	}{
		{
			name: "bare hash in same release line", currentVersion: "42989fe", commitQuery: "42989fe",
			tags: []string{"0.20.1", "0.20.3", "0.20.4"}, baseline: "0.20.1", target: "0.20.4",
			wantKind: server.UpdateKindApplication,
		},
		{
			name: "bare hash across minor boundary", currentVersion: "42989fe", commitQuery: "42989fe",
			tags: []string{"0.20.4", "0.21.0"}, baseline: "0.20.4", target: "0.21.0",
			wantKind: server.UpdateKindInfrastructure,
		},
		{
			name: "QA candidate", currentVersion: "qa-6db1ea1ade2a", commitQuery: "6db1ea1ade2a",
			tags: []string{"0.20.4", "0.21.0"}, baseline: "0.20.4", target: "0.21.0",
			wantKind: server.UpdateKindInfrastructure,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := &fakeHost{
				checkoutTag: test.baseline, tags: test.tags, commitTags: []string{test.baseline}, pid: 4242, alive: true,
			}
			svc := newTestService(test.currentVersion, "/opt/x", t.TempDir(), host)

			status := check(t, svc)
			if host.commitQuery != test.commitQuery {
				t.Fatalf("commit lookup = %q, want %q", host.commitQuery, test.commitQuery)
			}
			if status.LastCheck.Error != "" || !status.LastCheck.UpdateAvailable ||
				status.LastCheck.LatestTag != test.target || status.LastCheck.UpdateKind != test.wantKind {
				t.Fatalf("last check = %+v, want %s update to %s", status.LastCheck, test.wantKind, test.target)
			}

			status, err := svc.Apply(context.Background(), admin, test.target)
			if err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if host.commitCalls != 1 {
				t.Fatalf("commit lookups = %d, want 1 shared by Check and Apply", host.commitCalls)
			}
			if len(host.kinds) != 1 || host.kinds[0] != string(test.wantKind) {
				t.Fatalf("update kinds = %v, want [%s]", host.kinds, test.wantKind)
			}
			if status.Run == nil || status.Run.UpdateKind != test.wantKind {
				t.Fatalf("run = %+v, want %s update", status.Run, test.wantKind)
			}
		})
	}
}

func TestCheckUsesEmbeddedQACandidateBaseline(t *testing.T) {
	host := &fakeHost{tags: []string{"0.20.4", "0.21.0"}}
	status := check(t, newTestService("qa-0.20.4-6db1ea1ade2a", "/opt/x", t.TempDir(), host))
	if host.commitCalls != 0 {
		t.Fatalf("commit lookups = %d, want none for embedded baseline", host.commitCalls)
	}
	if status.LastCheck.Error != "" || !status.LastCheck.UpdateAvailable ||
		status.LastCheck.LatestTag != "0.21.0" || status.LastCheck.UpdateKind != server.UpdateKindInfrastructure {
		t.Fatalf("last check = %+v, want infrastructure update from 0.20.4 to 0.21.0", status.LastCheck)
	}
}

// TestCommitFromVersionRecognizesReleaseCandidatesOnly checks which version
// stamps the service looks up on origin by their commit. A QA stamp with an
// embedded baseline needs no lookup, and local QA stamps cannot be resolved.
func TestCommitFromVersionRecognizesReleaseCandidatesOnly(t *testing.T) {
	for _, test := range []struct {
		version string
		want    string // the commit looked up on origin, if any
		ok      bool
	}{
		{version: "42989fe", want: "42989fe", ok: true},
		{version: "qa-6db1ea1ade2a", want: "6db1ea1ade2a", ok: true},
		{version: "qa-0.20.4-6db1ea1ade2a", ok: true},
		{version: "qa-local-6db1ea1ade2a-clean-20260927", ok: false},
		{version: "qa-local-6db1ea1ade2a", ok: false},
		{version: "qa-", ok: false},
		{version: "dev", ok: false},
	} {
		t.Run(test.version, func(t *testing.T) {
			host := &fakeHost{tags: []string{"0.20.4", "0.21.0"}, commitTags: []string{"0.20.4"}}
			status := check(t, newTestService(test.version, "/opt/x", t.TempDir(), host))
			if host.commitQuery != test.want {
				t.Fatalf("version %q: commit lookup = %q, want %q", test.version, host.commitQuery, test.want)
			}
			if ok := status.LastCheck.Error == ""; ok != test.ok {
				t.Fatalf("version %q: resolved = %v (%+v), want %v", test.version, ok, status.LastCheck, test.ok)
			}
		})
	}
}

func TestCheckDoesNotClaimUnknownCommitIsUpToDate(t *testing.T) {
	for _, currentVersion := range []string{"42989fe", "qa-6db1ea1ade2a"} {
		t.Run(currentVersion, func(t *testing.T) {
			host := &fakeHost{tags: []string{"0.20.4"}}
			status := check(t, newTestService(currentVersion, "/opt/x", t.TempDir(), host))
			if status.LastCheck.Error == "" || status.LastCheck.UpdateAvailable {
				t.Fatalf("last check = %+v, want a version resolution error", status.LastCheck)
			}
		})
	}
}

func TestApplyUsesInfrastructurePathWhenHashCannotBeResolved(t *testing.T) {
	for _, test := range []struct {
		name      string
		commitErr error
	}{
		{name: "untagged"},
		{name: "ambiguous", commitErr: errors.New("commit prefix matches multiple tagged commits")},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := &fakeHost{
				tags: []string{"0.20.4"}, commitErr: test.commitErr, pid: 4242, alive: true,
			}
			svc := newTestService("42989fe", "/opt/x", t.TempDir(), host)
			status, err := svc.Apply(context.Background(), admin, "0.20.4")
			if err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if len(host.kinds) != 1 || host.kinds[0] != server.UpdateKindInfrastructure {
				t.Fatalf("update kinds = %v, want [infrastructure]", host.kinds)
			}
			if status.Run == nil || status.Run.UpdateKind != server.UpdateKindInfrastructure {
				t.Fatalf("run = %+v, want infrastructure update", status.Run)
			}
		})
	}
}

func TestApplyLifecycle(t *testing.T) {
	lifecycle := &recordingUpdateLifecyclePublisher{}
	host := &fakeHost{tags: []string{"0.1", "0.2"}, pid: 4242, alive: true}
	host.beforeStart = func() {
		if len(lifecycle.events) != 1 || lifecycle.events[0].state != "started" {
			t.Fatalf("updater launched before update-started dispatch: %+v", lifecycle.events)
		}
	}
	svc := newUpdateService("0.1", "/opt/x", storage.New(t.TempDir()), host, lifecycle)

	status, err := svc.Apply(context.Background(), admin, "")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(host.started) != 1 || host.started[0] != "0.2" {
		t.Fatalf("started = %v, want [0.2]", host.started)
	}
	if len(host.kinds) != 1 || host.kinds[0] != server.UpdateKindInfrastructure {
		t.Fatalf("update kinds = %v, want [infrastructure]", host.kinds)
	}
	if status.Run == nil || status.Run.State != "running" || status.Run.Target != "0.2" {
		t.Fatalf("run status = %+v, want running 0.2", status.Run)
	}
	wantEvent := updateLifecycleEvent{state: "started", target: "0.2", kind: server.UpdateKindInfrastructure, startedBy: "admin@example.com"}
	if len(lifecycle.events) != 1 || lifecycle.events[0] != wantEvent {
		t.Fatalf("update-started events = %+v, want [%+v]", lifecycle.events, wantEvent)
	}

	// Second apply while the first is alive must refuse.
	if _, err := svc.Apply(context.Background(), admin, ""); !errors.Is(err, server.ErrUpdateInProgress) {
		t.Fatalf("second Apply err = %v, want ErrUpdateInProgress", err)
	}
	if len(lifecycle.events) != 1 {
		t.Fatalf("in-progress Apply published another event: %+v", lifecycle.events)
	}

	// Process death without a done marker reads as failure.
	host.alive = false
	if status, _ := svc.Status(context.Background(), admin); status.Run == nil || status.Run.State != "failed" {
		t.Fatalf("run after crash = %+v, want failed", status.Run)
	}

	// A finished marker wins over liveness.
	writeDone(t, host.launches[0].DonePath, 0, 99)
	if status, _ := svc.Status(context.Background(), admin); status.Run == nil || status.Run.State != "succeeded" {
		t.Fatalf("run after done marker = %+v, want succeeded", status.Run)
	}
}

func TestRunStatusReportsCleanLogAndStructuredProgress(t *testing.T) {
	dataDir := t.TempDir()
	host := &fakeHost{tags: []string{"0.1", "0.2"}, pid: 4242, alive: true}
	svc := newTestService("0.1", "/opt/x", dataDir, host)
	if _, err := svc.Apply(context.Background(), admin, "0.2"); err != nil {
		t.Fatal(err)
	}
	launch := host.launches[0]
	if err := os.WriteFile(launch.LogPath, []byte("\x1b[1;36m==> Installing healer\x1b[0m\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantProgress := server.Progress{
		Phase: "workspace-migration", Message: "Recycling workspace 3 of 8",
		Completed: 2, Total: 8, CurrentItem: "astrology", UpdatedAt: 123,
		SetupFailures: []string{"project-needing-repair"},
	}
	writeJSON(t, launch.ProgressPath, wantProgress)

	status, err := svc.Status(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}
	run := status.Run
	if run == nil {
		t.Fatal("run status is nil")
	}
	if run.Log != "==> Installing healer\n" {
		t.Fatalf("clean log = %q", run.Log)
	}
	if run.LogUpdatedAt == 0 {
		t.Fatal("log update timestamp is missing")
	}
	if run.Progress == nil || !reflect.DeepEqual(*run.Progress, wantProgress) {
		t.Fatalf("progress = %+v, want %+v", run.Progress, wantProgress)
	}
	writeDone(t, launch.DonePath, 0, 456)
	// The completed update still exposes project warnings after a server restart.
	restarted := newTestService("0.2", "/opt/x", dataDir, host)
	status, err = restarted.Status(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}
	run = status.Run
	if run == nil || run.State != server.RunStateSucceeded || run.Progress == nil || !reflect.DeepEqual(*run.Progress, wantProgress) {
		t.Fatalf("completed update lost setup warnings: %+v", run)
	}
}

func TestReconcileLifecycleCheckpointsTerminalEventAcrossRestart(t *testing.T) {
	for _, test := range []struct {
		name      string
		exitCode  int
		wantState string
	}{
		{name: "succeeded", exitCode: 0, wantState: "succeeded"},
		{name: "failed", exitCode: 1, wantState: "failed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			dataDir := t.TempDir()
			host := &fakeHost{}
			publisher := &recordingUpdateLifecyclePublisher{}
			store := storage.New(dataDir)
			svc := newUpdateService("0.4.0", "/opt/x", store, host, publisher)
			record := server.RunRecord{
				Target: "0.5.0", UpdateKind: server.UpdateKindInfrastructure,
				StartedAt: 10, StartedBy: "admin@example.com", PID: 4242,
			}
			if err := store.Reset(); err != nil {
				t.Fatal(err)
			}
			if err := store.SaveRecord(record); err != nil {
				t.Fatal(err)
			}
			writeDone(t, statePath(dataDir, server.DoneFile), test.exitCode, 20)

			// The reconciler's first pass runs before it returns.
			if err := svc.StartLifecycleReconciler(ctx); err != nil {
				t.Fatalf("StartLifecycleReconciler: %v", err)
			}
			want := updateLifecycleEvent{
				state: test.wantState, target: "0.5.0",
				kind: server.UpdateKindInfrastructure, startedBy: "admin@example.com",
			}
			if len(publisher.events) != 1 || publisher.events[0] != want {
				t.Fatalf("events = %+v, want [%+v]", publisher.events, want)
			}

			// The marker is durable: neither another pass in this process nor a
			// newly constructed replacement service publishes the event again.
			if err := svc.StartLifecycleReconciler(ctx); err != nil {
				t.Fatal(err)
			}
			restartedPublisher := &recordingUpdateLifecyclePublisher{}
			restarted := newUpdateService("0.5.0", "/opt/x", storage.New(dataDir), host, restartedPublisher)
			if err := restarted.StartLifecycleReconciler(ctx); err != nil {
				t.Fatal(err)
			}
			if len(publisher.events) != 1 || len(restartedPublisher.events) != 0 {
				t.Fatalf("terminal event was duplicated: first=%+v restarted=%+v", publisher.events, restartedPublisher.events)
			}
		})
	}
}

func TestApplyStartsApplicationDeploymentWithinReleaseLine(t *testing.T) {
	host := &fakeHost{checkoutTag: "0.3.1", tags: []string{"0.3.1", "0.3.2"}, pid: 4242, alive: true}
	svc := newTestService("0.3.1", "/opt/x", t.TempDir(), host)
	status, err := svc.Apply(context.Background(), admin, "0.3.2")
	if err != nil {
		t.Fatal(err)
	}
	if len(host.kinds) != 1 || host.kinds[0] != server.UpdateKindApplication {
		t.Fatalf("update kinds = %v, want [application]", host.kinds)
	}
	if status.Run == nil || status.Run.UpdateKind != server.UpdateKindApplication {
		t.Fatalf("run = %+v, want application update", status.Run)
	}
}

func TestApplyValidatesTag(t *testing.T) {
	host := &fakeHost{tags: []string{"0.1"}}
	svc := newTestService("0.1", "/opt/x", t.TempDir(), host)
	caller := admin
	caller.Email = "a@b.c"
	if _, err := svc.Apply(context.Background(), caller, "0.9"); !errors.Is(err, server.ErrUnknownTag) {
		t.Fatalf("Apply(unknown tag) err = %v, want ErrUnknownTag", err)
	}
	host.tags = []string{"nightly"}
	if _, err := svc.Apply(context.Background(), caller, ""); !errors.Is(err, server.ErrNoReleaseTag) {
		t.Fatalf("Apply(no releases) err = %v, want ErrNoReleaseTag", err)
	}
}

// TestApplyRetryPreservesInfrastructureKind simulates a failed infrastructure
// update where the backend binary has already been replaced by the new
// release. Re-applying toward the same target must keep the host convergence
// path that actually failed, even though classifying against the running
// version would otherwise collapse the run to an application-only deploy.
func TestApplyRetryPreservesInfrastructureKind(t *testing.T) {
	dataDir := t.TempDir()
	host := &fakeHost{tags: []string{"0.11.0", "0.12.0"}, pid: 4242}
	svc := newTestService("0.11.0", "/opt/x", dataDir, host)

	if _, err := svc.Apply(context.Background(), admin, "0.12.0"); err != nil {
		t.Fatalf("first Apply: %v", err)
	}
	if got := host.kinds[len(host.kinds)-1]; got != server.UpdateKindInfrastructure {
		t.Fatalf("first run kind = %s, want infrastructure", got)
	}

	// Mark the in-flight run as failed by clearing liveness and dropping a
	// done marker. The Service is restarted to mimic the backend restart
	// that the failing updater triggered before the partial install settled.
	host.alive = false
	writeDone(t, host.launches[0].DonePath, 1, 1)
	if err := storage.New(dataDir).SaveRecord(server.RunRecord{
		Target: "0.12.0", UpdateKind: server.UpdateKindInfrastructure,
		StartedAt: 1, StartedBy: "admin@example.com", PID: 4242,
	}); err != nil {
		t.Fatal(err)
	}

	// New binary is now reporting 0.12.0 because the previous infrastructure
	// step rebuilt it before failing. A naive classification would now
	// return application; the retry must instead re-use the failed kind.
	svc2 := newTestService("0.12.0", "/opt/x", dataDir, host)
	host.checkoutTag = "0.12.0"
	host.alive = true
	if _, err := svc2.Apply(context.Background(), admin, "0.12.0"); err != nil {
		t.Fatalf("retry Apply: %v", err)
	}
	if got := host.kinds[len(host.kinds)-1]; got != server.UpdateKindInfrastructure {
		t.Fatalf("retry kind = %s, want infrastructure (preserved from failed run)", got)
	}
}

// TestApplyRetryReclassifiesWhenTargetChanges confirms that re-applying toward
// a different tag is free to pick up a fresh classification. Only a retry
// against the exact same target reuses the failed run's kind.
func TestApplyRetryReclassifiesWhenTargetChanges(t *testing.T) {
	dataDir := t.TempDir()
	host := &fakeHost{checkoutTag: "0.11.0", tags: []string{"0.11.0", "0.12.0"}, pid: 4242}
	svc := newTestService("0.11.0", "/opt/x", dataDir, host)

	if _, err := svc.Apply(context.Background(), admin, "0.12.0"); err != nil {
		t.Fatal(err)
	}
	host.alive = false
	writeDone(t, host.launches[0].DonePath, 1, 1)
	if err := storage.New(dataDir).SaveRecord(server.RunRecord{
		Target: "0.12.0", UpdateKind: server.UpdateKindInfrastructure,
		StartedAt: 1, StartedBy: "admin@example.com", PID: 4242,
	}); err != nil {
		t.Fatal(err)
	}
	host.alive = true

	if _, err := svc.Apply(context.Background(), admin, "0.11.0"); err != nil {
		t.Fatal(err)
	}
	if got := host.kinds[len(host.kinds)-1]; got != server.UpdateKindApplication {
		t.Fatalf("downgrade kind = %s, want application (no preservation across targets)", got)
	}
}

// TestApplyStartUpdaterFailureClearsStaleRecord pins down the contract that
// Reset() + RemoveRecord() together guarantee: a launch that never made it
// past StartUpdater must not leave a half-written run.json behind for
// Status() to resurrect as a phantom failed run. Without this, an admin
// could see the previous target's stale record with an empty log and no
// progress, and assume the new attempt had failed.
func TestApplyStartUpdaterFailureClearsStaleRecord(t *testing.T) {
	dataDir := t.TempDir()
	host := &fakeHost{tags: []string{"0.11.0", "0.12.0"}, pid: 4242}
	lifecycle := &recordingUpdateLifecyclePublisher{}
	svc := newUpdateService("0.11.0", "/opt/x", storage.New(dataDir), host, lifecycle)

	// Land a prior failed infrastructure run on disk so the retry starts
	// from the realistic partial-install state.
	if _, err := svc.Apply(context.Background(), admin, "0.12.0"); err != nil {
		t.Fatal(err)
	}
	host.alive = false
	writeDone(t, host.launches[0].DonePath, 1, 1)

	// Now retry. StartUpdater fails; Apply must clear the previous run.json.
	host.startErr = errors.New("synthetic launch failure")
	host.alive = true
	status, err := svc.Apply(context.Background(), admin, "0.12.0")
	if err == nil {
		t.Fatalf("Apply err = nil, want synthetic launch failure")
	}
	if status.Run != nil {
		t.Fatalf("status.Run = %+v, want nil so the UI does not show a phantom failed run", status.Run)
	}
	if _, err := os.Stat(statePath(dataDir, server.RunFile)); !os.IsNotExist(err) {
		t.Fatalf("run.json still present after StartUpdater failure: err=%v", err)
	}
	if _, err := os.Stat(statePath(dataDir, server.ProgressFile)); !os.IsNotExist(err) {
		t.Fatalf("progress.json still present after StartUpdater failure: err=%v", err)
	}
	wantStates := []string{"started", "started", "failed"}
	if len(lifecycle.events) != len(wantStates) {
		t.Fatalf("lifecycle events = %+v, want states %v", lifecycle.events, wantStates)
	}
	for index, want := range wantStates {
		if lifecycle.events[index].state != want {
			t.Fatalf("lifecycle event states = %+v, want %v", lifecycle.events, wantStates)
		}
	}
}

// TestOnlyAdministratorsMayUseTheUpdateFlow checks that the service refuses
// every operation to a caller who is not an administrator, before it reaches
// origin, starts anything, or records an audit entry.
func TestOnlyAdministratorsMayUseTheUpdateFlow(t *testing.T) {
	host := &fakeHost{tags: []string{"0.1", "0.2"}, pid: 4242, alive: true}
	lifecycle := &recordingUpdateLifecyclePublisher{}
	recorder := &updateAuditRecorder{}
	svc := newUpdateService("0.1", "/opt/x", storage.New(t.TempDir()), host, lifecycle, service.WithAudit(recorder))
	ctx := context.Background()

	if err := svc.Authorize(member); !errors.Is(err, server.ErrAdminRequired) {
		t.Errorf("Authorize(member) = %v, want ErrAdminRequired", err)
	}
	if _, err := svc.Status(ctx, member); !errors.Is(err, server.ErrAdminRequired) {
		t.Errorf("Status(member) = %v, want ErrAdminRequired", err)
	}
	if _, err := svc.Check(ctx, member); !errors.Is(err, server.ErrAdminRequired) {
		t.Errorf("Check(member) = %v, want ErrAdminRequired", err)
	}
	// The administrator check comes before the tag check.
	if _, err := svc.ReleaseNotes(ctx, member, "not-a-tag"); !errors.Is(err, server.ErrAdminRequired) {
		t.Errorf("ReleaseNotes(member) = %v, want ErrAdminRequired", err)
	}
	if _, err := svc.Apply(ctx, member, "0.2"); !errors.Is(err, server.ErrAdminRequired) {
		t.Errorf("Apply(member) = %v, want ErrAdminRequired", err)
	}
	if got := server.ErrAdminRequired.Error(); got != "admin only" {
		t.Errorf("ErrAdminRequired = %q, want the API's \"admin only\"", got)
	}
	if host.tagsCalls != 0 || host.notesCalls != 0 || len(host.started) != 0 {
		t.Errorf("host reached for a member: %+v", host)
	}
	if len(lifecycle.events) != 0 || len(recorder.entries) != 0 {
		t.Errorf("member call published %+v and audited %+v", lifecycle.events, recorder.entries)
	}

	if err := svc.Authorize(admin); err != nil {
		t.Errorf("Authorize(admin) = %v", err)
	}
}

func TestCheckReportsAnUnreachableOrigin(t *testing.T) {
	host := &fakeHost{tagsErr: errors.New("git ls-remote: could not resolve host")}
	status := check(t, newTestService("0.1", "/opt/x", t.TempDir(), host))
	if status.LastCheck.Error != "git ls-remote: could not resolve host" || status.LastCheck.UpdateAvailable ||
		status.LastCheck.LatestTag != "" || status.LastCheck.CheckedAt == 0 {
		t.Fatalf("last check = %+v, want the origin failure and no update", status.LastCheck)
	}
}

// TestCheckResolvesADirtyHashStampedBuild covers `git describe --always
// --dirty` output for an untagged checkout, which carries the commit before
// the suffix.
func TestCheckResolvesADirtyHashStampedBuild(t *testing.T) {
	host := &fakeHost{checkoutTag: "0.20.1", tags: []string{"0.20.1", "0.20.4"}, commitTags: []string{"0.20.1"}}
	status := check(t, newTestService("42989fe-dirty", "/opt/x", t.TempDir(), host))
	if host.commitQuery != "42989fe" {
		t.Fatalf("commit lookup = %q, want 42989fe", host.commitQuery)
	}
	if status.LastCheck.Error != "" || !status.LastCheck.UpdateAvailable || status.LastCheck.UpdateKind != server.UpdateKindApplication {
		t.Fatalf("last check = %+v, want an application update from 0.20.1", status.LastCheck)
	}
}

// TestHashStampedBuildResolvesAgainWhenItsTagLeavesOrigin checks that the
// cached baseline is reused only while its tag still exists on origin.
func TestHashStampedBuildResolvesAgainWhenItsTagLeavesOrigin(t *testing.T) {
	host := &fakeHost{tags: []string{"0.20.1", "0.20.4"}, commitTags: []string{"0.20.1"}}
	svc := newTestService("42989fe", "/opt/x", t.TempDir(), host)
	check(t, svc)
	check(t, svc)
	if host.commitCalls != 1 {
		t.Fatalf("commit lookups = %d, want 1 while the baseline tag exists", host.commitCalls)
	}

	// The release was re-tagged: 0.20.1 is gone and the commit is now 0.20.2.
	host.tags = []string{"0.20.2", "0.20.4"}
	host.commitTags = []string{"0.20.2"}
	status := check(t, svc)
	if host.commitCalls != 2 {
		t.Fatalf("commit lookups = %d, want a new lookup once the cached tag left origin", host.commitCalls)
	}
	if status.LastCheck.Error != "" || !status.LastCheck.UpdateAvailable {
		t.Fatalf("last check = %+v, want an update from 0.20.2", status.LastCheck)
	}
}

// TestApplyRefusesASecondApplyWhileTheFirstIsLaunching covers two
// administrators applying at once: the second arrives after the first has
// announced the update but before its updater has started.
func TestApplyRefusesASecondApplyWhileTheFirstIsLaunching(t *testing.T) {
	host := &fakeHost{tags: []string{"0.1", "0.2"}, pid: 4242, alive: true}
	lifecycle := &recordingUpdateLifecyclePublisher{}
	svc := newUpdateService("0.1", "/opt/x", storage.New(t.TempDir()), host, lifecycle)
	var secondErr error
	host.beforeStart = func() {
		host.beforeStart = nil
		_, secondErr = svc.Apply(context.Background(), admin, "0.2")
	}

	if _, err := svc.Apply(context.Background(), admin, "0.2"); err != nil {
		t.Fatalf("first Apply: %v", err)
	}
	if !errors.Is(secondErr, server.ErrUpdateInProgress) {
		t.Fatalf("second Apply = %v, want ErrUpdateInProgress", secondErr)
	}
	if len(host.started) != 1 || len(lifecycle.events) != 1 {
		t.Fatalf("started %v with events %+v, want one launch", host.started, lifecycle.events)
	}
}

// TestApplyFailsBeforeAnnouncingWhenRunStateCannotBeWritten checks that an
// update whose run state cannot be prepared is neither announced nor started.
func TestApplyFailsBeforeAnnouncingWhenRunStateCannotBeWritten(t *testing.T) {
	for _, test := range []struct {
		name   string
		damage func(t *testing.T, dataDir string, store *faultyStore)
	}{
		{"state folder blocked by a file", func(t *testing.T, dataDir string, _ *faultyStore) {
			if err := os.WriteFile(statePath(dataDir, ""), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"previous done marker cannot be cleared", func(t *testing.T, dataDir string, _ *faultyStore) {
			obstruct(t, statePath(dataDir, server.DoneFile))
		}},
		{"preparing phase cannot be saved", func(_ *testing.T, _ string, store *faultyStore) {
			store.failSaveProgress = true
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			dataDir := t.TempDir()
			host := &fakeHost{tags: []string{"0.1", "0.2"}, pid: 4242, alive: true}
			lifecycle := &recordingUpdateLifecyclePublisher{}
			store := &faultyStore{Store: storage.New(dataDir)}
			svc := newUpdateService("0.1", "/opt/x", store, host, lifecycle)
			test.damage(t, dataDir, store)

			status, err := svc.Apply(context.Background(), admin, "0.2")
			if err == nil {
				t.Fatal("Apply succeeded without its run state")
			}
			if len(host.started) != 0 || len(lifecycle.events) != 0 || status.Run != nil {
				t.Fatalf("started %v, events %+v, run %+v, want nothing", host.started, lifecycle.events, status.Run)
			}
		})
	}
}

// TestApplyReportsAnUpdaterItCouldNotRecord covers a run.json write that
// fails after the updater has already started: the update is under way, so
// it stays announced, and the administrator is told it is not tracked.
func TestApplyReportsAnUpdaterItCouldNotRecord(t *testing.T) {
	dataDir := t.TempDir()
	host := &fakeHost{tags: []string{"0.1", "0.2"}, pid: 4242, alive: true}
	lifecycle := &recordingUpdateLifecyclePublisher{}
	store := &faultyStore{Store: storage.New(dataDir)}
	svc := newUpdateService("0.1", "/opt/x", store, host, lifecycle)
	host.beforeStart = func() { store.failSaveRecord = true }

	status, err := svc.Apply(context.Background(), admin, "0.2")
	if !errors.Is(err, errDiskFull) {
		t.Fatalf("Apply = %v, want the record write failure", err)
	}
	if len(host.started) != 1 || len(lifecycle.events) != 1 || lifecycle.events[0].state != "started" {
		t.Fatalf("started %v with events %+v, want the launched update announced", host.started, lifecycle.events)
	}
	if status.Run != nil {
		t.Fatalf("run = %+v, want none recorded", status.Run)
	}
}

// TestStatusSurvivesAnUnreadableLog checks that a log that cannot be read
// leaves the run reported, only without its output.
func TestStatusSurvivesAnUnreadableLog(t *testing.T) {
	dataDir := t.TempDir()
	host := &fakeHost{tags: []string{"0.1", "0.2"}, pid: 4242, alive: true}
	svc := newTestService("0.1", "/opt/x", dataDir, host)
	if _, err := svc.Apply(context.Background(), admin, "0.2"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(host.launches[0].LogPath); err != nil {
		t.Fatal(err)
	}
	obstruct(t, host.launches[0].LogPath)

	status, err := svc.Status(context.Background(), admin)
	if err != nil {
		t.Fatal(err)
	}
	if status.Run == nil || status.Run.State != server.RunStateRunning || status.Run.Log != "" || status.Run.LogUpdatedAt != 0 {
		t.Fatalf("run = %+v, want the running update without a log", status.Run)
	}
}
