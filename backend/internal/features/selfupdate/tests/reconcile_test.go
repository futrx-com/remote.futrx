package tests

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate"
	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate/storage"
)

// leftoverRun is the run a previous backend started toward 0.5.0.
var leftoverRun = service.RunRecord{
	Target: "0.5.0", UpdateKind: selfupdate.UpdateKindInfrastructure,
	StartedAt: 10, StartedBy: "admin@example.com", PID: 4242,
}

// recordLeftoverRun leaves leftoverRun on disk in dataDir, finished with
// exitCode, or still without a done marker when exitCode is negative.
func recordLeftoverRun(t *testing.T, dataDir string, exitCode int) {
	t.Helper()
	store := storage.New(dataDir)
	if err := store.Reset(); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRecord(leftoverRun); err != nil {
		t.Fatal(err)
	}
	if exitCode >= 0 {
		writeDone(t, statePath(dataDir, selfupdate.DoneFile), exitCode, 20)
	}
}

func TestReconcilerDoesNothingWithoutARun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	publisher := &recordingUpdateLifecyclePublisher{}
	svc := service.New("0.4.0", "/opt/x", storage.New(t.TempDir()), &fakeHost{}, publisher)
	if err := svc.StartLifecycleReconciler(ctx); err != nil {
		t.Fatalf("first boot: %v", err)
	}
	if len(publisher.events) != 0 {
		t.Fatalf("events = %+v, want none", publisher.events)
	}
}

func TestReconcilerReportsCorruptRunState(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dataDir := t.TempDir()
	recordLeftoverRun(t, dataDir, 0)
	writeJSON(t, statePath(dataDir, selfupdate.RunFile), "not a run record")
	publisher := &recordingUpdateLifecyclePublisher{}
	svc := service.New("0.5.0", "/opt/x", storage.New(dataDir), &fakeHost{}, publisher)

	err := svc.StartLifecycleReconciler(ctx)
	if err == nil || !strings.HasPrefix(err.Error(), "read update lifecycle state: ") {
		t.Fatalf("StartLifecycleReconciler = %v, want the read failure for the startup log", err)
	}
	if len(publisher.events) != 0 {
		t.Fatalf("events = %+v, want none from an unreadable record", publisher.events)
	}
	if status, _ := svc.Status(ctx, admin); status.Run != nil {
		t.Fatalf("run = %+v, want none from an unreadable record", status.Run)
	}
}

func TestReconcilerReportsAnUpdaterThatDiedWithoutAResult(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dataDir := t.TempDir()
	recordLeftoverRun(t, dataDir, -1)
	host := &fakeHost{alive: false}
	publisher := &recordingUpdateLifecyclePublisher{}
	svc := service.New("0.4.0", "/opt/x", storage.New(dataDir), host, publisher)

	if err := svc.StartLifecycleReconciler(ctx); err != nil {
		t.Fatal(err)
	}
	want := updateLifecycleEvent{state: "failed", target: "0.5.0", kind: selfupdate.UpdateKindInfrastructure, startedBy: "admin@example.com"}
	if len(publisher.events) != 1 || publisher.events[0] != want {
		t.Fatalf("events = %+v, want [%+v]", publisher.events, want)
	}
	status, _ := svc.Status(ctx, admin)
	if status.Run == nil || status.Run.State != selfupdate.RunStateFailed || status.Run.ExitCode != nil ||
		!strings.HasSuffix(status.Run.Log, "(updater process exited without reporting a result)") {
		t.Fatalf("run = %+v, want failed without an exit code", status.Run)
	}

	restartedPublisher := &recordingUpdateLifecyclePublisher{}
	restarted := service.New("0.4.0", "/opt/x", storage.New(dataDir), host, restartedPublisher)
	if err := restarted.StartLifecycleReconciler(ctx); err != nil {
		t.Fatal(err)
	}
	if len(restartedPublisher.events) != 0 {
		t.Fatalf("restarted backend published %+v again", restartedPublisher.events)
	}
}

// TestReconcilerPublishesWhenALiveRunFinishes covers the replacement backend:
// the updater is still running when it starts, so the first pass publishes
// nothing, and a later tick publishes once the done marker appears.
func TestReconcilerPublishesWhenALiveRunFinishes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dataDir := t.TempDir()
	recordLeftoverRun(t, dataDir, -1)
	publisher := channelUpdateLifecyclePublisher{events: make(chan updateLifecycleEvent, 4)}
	store := storage.New(dataDir)
	svc := service.New("0.4.0", "/opt/x", store, &fakeHost{alive: true}, publisher)

	if err := svc.StartLifecycleReconciler(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-publisher.events:
		t.Fatalf("published %+v while the updater was still running", event)
	default:
	}

	writeDone(t, statePath(dataDir, selfupdate.DoneFile), 0, 20)
	want := updateLifecycleEvent{state: "succeeded", target: "0.5.0", kind: selfupdate.UpdateKindInfrastructure, startedBy: "admin@example.com"}
	select {
	case event := <-publisher.events:
		if event != want {
			t.Fatalf("event = %+v, want %+v", event, want)
		}
	case <-time.After(5 * selfupdate.LifecycleReconcileInterval):
		t.Fatal("the reconciler did not publish the finished run")
	}

	// The delivery is checkpointed right after the publish returns.
	deadline := time.Now().Add(5 * time.Second)
	for {
		record, err := store.Record()
		if err == nil && record.PublishedTerminalState == selfupdate.RunStateSucceeded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("record = %+v, %v, want the delivery checkpointed", record, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestReconcilerPassOverlappingASlowSubscriberDoesNotRedeliver starts a
// second pass while a subscriber is still handling the first delivery, as a
// tick does when a subscriber is slow.
func TestReconcilerPassOverlappingASlowSubscriberDoesNotRedeliver(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dataDir := t.TempDir()
	recordLeftoverRun(t, dataDir, 0)
	publisher := &recordingUpdateLifecyclePublisher{}
	svc := service.New("0.5.0", "/opt/x", storage.New(dataDir), &fakeHost{}, publisher)
	overlapped := false
	publisher.during = func(updateLifecycleEvent) {
		if overlapped {
			return
		}
		overlapped = true
		if err := svc.StartLifecycleReconciler(ctx); err != nil {
			t.Errorf("overlapping pass: %v", err)
		}
	}

	if err := svc.StartLifecycleReconciler(ctx); err != nil {
		t.Fatal(err)
	}
	if !overlapped || len(publisher.events) != 1 || publisher.events[0].state != "succeeded" {
		t.Fatalf("events = %+v, want one succeeded delivery", publisher.events)
	}
}

// TestReconcilerNeverStampsANewerRun starts a new update while a subscriber
// handles the previous run's terminal event. The previous delivery must not
// be recorded on the new run, whether or not the new run launched.
func TestReconcilerNeverStampsANewerRun(t *testing.T) {
	for _, test := range []struct {
		name       string
		startErr   error
		wantStates []string
	}{
		{name: "new run started", wantStates: []string{"succeeded", "started"}},
		{name: "new run failed to start", startErr: errors.New("synthetic launch failure"), wantStates: []string{"succeeded", "started", "failed"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			dataDir := t.TempDir()
			recordLeftoverRun(t, dataDir, 0)
			host := &fakeHost{tags: []string{"0.5.0", "0.6.0"}, pid: 5151, alive: true, startErr: test.startErr}
			publisher := &recordingUpdateLifecyclePublisher{}
			store := storage.New(dataDir)
			svc := service.New("0.5.0", "/opt/x", store, host, publisher)
			publisher.during = func(event updateLifecycleEvent) {
				if event.state == "succeeded" && event.target == "0.5.0" {
					if _, err := svc.Apply(ctx, admin, "0.6.0"); (err != nil) != (test.startErr != nil) {
						t.Errorf("Apply during delivery: %v", err)
					}
				}
			}

			err := svc.StartLifecycleReconciler(ctx)
			var states []string
			for _, event := range publisher.events {
				states = append(states, event.state)
			}
			if strings.Join(states, ",") != strings.Join(test.wantStates, ",") {
				t.Fatalf("events = %+v, want states %v", publisher.events, test.wantStates)
			}
			record, recordErr := store.Record()
			if test.startErr == nil {
				if err != nil {
					t.Fatalf("StartLifecycleReconciler: %v", err)
				}
				if recordErr != nil || record.Target != "0.6.0" || record.PublishedTerminalState != "" {
					t.Fatalf("new run record = %+v, %v, want 0.6.0 with nothing published", record, recordErr)
				}
				return
			}
			// The new run left no record, so the delivery cannot be stamped;
			// the reason reaches the startup log.
			if err == nil || !strings.HasPrefix(err.Error(), "reread update lifecycle state: ") {
				t.Fatalf("StartLifecycleReconciler = %v, want the reread failure", err)
			}
			if !errors.Is(recordErr, selfupdate.ErrNoRun) {
				t.Fatalf("record = %+v, %v, want none", record, recordErr)
			}
		})
	}
}

// TestReconcilerRedeliversWhenTheCheckpointCannotBeSaved checks that a lost
// checkpoint means the event is delivered again, never lost.
func TestReconcilerRedeliversWhenTheCheckpointCannotBeSaved(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dataDir := t.TempDir()
	recordLeftoverRun(t, dataDir, 1)
	store := &faultyStore{Store: storage.New(dataDir), failSaveRecord: true}
	publisher := &recordingUpdateLifecyclePublisher{}
	svc := service.New("0.4.0", "/opt/x", store, &fakeHost{}, publisher)

	err := svc.StartLifecycleReconciler(ctx)
	if !errors.Is(err, errDiskFull) || !strings.HasPrefix(err.Error(), "record published update lifecycle state: ") {
		t.Fatalf("StartLifecycleReconciler = %v, want the checkpoint failure", err)
	}
	store.failSaveRecord = false
	for pass := 0; pass < 2; pass++ {
		if err := svc.StartLifecycleReconciler(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(publisher.events) != 2 || publisher.events[0] != publisher.events[1] || publisher.events[1].state != "failed" {
		t.Fatalf("events = %+v, want the failed delivery repeated once after the lost checkpoint", publisher.events)
	}
}
