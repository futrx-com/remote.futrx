package tests

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/storage"
)

// captureLog collects what the package logs for the rest of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	log.SetOutput(&buffer)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &buffer
}

// One recipient whose devices cannot be read must not cost everyone else
// their notification.
func TestNotifySkipsARecipientWhoseDevicesCannotBeRead(t *testing.T) {
	svc, repo, sender := newTestService()
	ctx := context.Background()
	_ = svc.Subscribe(ctx, caller("a@example.com"), validSubscription("https://push.example.com/a"))
	_ = svc.Subscribe(ctx, caller("b@example.com"), validSubscription("https://push.example.com/b"))
	repo.listErr = map[string]error{"a@example.com": errors.New("disk read failed")}

	delivered := svc.Notify(ctx, []string{"a@example.com", "b@example.com"}, service.Notification{Title: "hi"})

	if got := sender.endpoints(); delivered != 1 || len(got) != 1 || got[0] != "https://push.example.com/b" {
		t.Fatalf("delivered %d to %v, want only b's device", delivered, got)
	}
}

// The device accepted the notification; failing to record when is no reason
// to report it as undelivered.
func TestNotifyCountsADeliveryWhoseRecordCannotBeSaved(t *testing.T) {
	svc, repo, sender := newTestService()
	ctx := context.Background()
	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/a"))
	repo.saveErr = errors.New("disk full")

	if delivered := svc.Notify(ctx, []string{"ops@example.com"}, service.Notification{Title: "hi"}); delivered != 1 {
		t.Fatalf("delivered = %d, want 1", delivered)
	}
	if len(sender.endpoints()) != 1 {
		t.Fatal("the notification was not sent")
	}
	if stored, _ := repo.List(ctx, "ops@example.com"); len(stored) != 1 || stored[0].LastSentAt != 0 {
		t.Fatalf("stored = %+v, want the device unchanged", stored)
	}
}

// A retired device that cannot be pruned now is kept, so the next fan-out
// tries again rather than losing track of it.
func TestNotifyKeepsARetiredDeviceWhenPruningFails(t *testing.T) {
	svc, repo, sender := newTestService()
	ctx := context.Background()
	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/dead"))
	sender.fail["https://push.example.com/dead"] = push.ErrGone
	repo.deleteErr = errors.New("disk full")

	if delivered := svc.Notify(ctx, []string{"ops@example.com"}, service.Notification{Title: "hi"}); delivered != 0 {
		t.Fatalf("delivered = %d, want 0", delivered)
	}
	if stored, _ := repo.List(ctx, "ops@example.com"); len(stored) != 1 {
		t.Fatalf("stored = %+v, want the retired device kept for the next attempt", stored)
	}
}

func TestNotifyIgnoresBlankRecipients(t *testing.T) {
	svc, _, sender := newTestService()
	ctx := context.Background()
	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/a"))

	delivered := svc.Notify(ctx, []string{"", "   ", "ops@example.com"}, service.Notification{Title: "hi"})

	if delivered != 1 || len(sender.endpoints()) != 1 {
		t.Fatalf("delivered %d to %v, want the one real recipient", delivered, sender.endpoints())
	}
}

// The subscription id in an endpoint is a bearer capability to notify that
// device, so a failed delivery logs only the push service's host.
func TestDeliveryFailuresLogOnlyThePushServiceHost(t *testing.T) {
	svc, _, sender := newTestService()
	ctx := context.Background()
	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/secret-device-token"))
	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://bare.example.com"))
	sender.fail["https://push.example.com/secret-device-token"] = errors.New("503 service unavailable")
	sender.fail["https://bare.example.com"] = errors.New("503 service unavailable")
	logged := captureLog(t)

	svc.Notify(ctx, []string{"ops@example.com"}, service.Notification{Title: "hi"})

	got := logged.String()
	if strings.Contains(got, "secret-device-token") {
		t.Fatalf("log exposed the subscription id: %s", got)
	}
	for _, host := range []string{"deliver to push.example.com:", "deliver to bare.example.com:"} {
		if !strings.Contains(got, host) {
			t.Fatalf("log = %q, want it to name %q", got, host)
		}
	}
}

// The chat notifier releases its "already notified" slot when a background
// delivery reached nobody, so the count it is handed must be exact.
func TestNotifyAsyncReportsZeroWhenNoDeviceAccepted(t *testing.T) {
	svc, _, sender := newTestService()
	_ = svc.Subscribe(context.Background(), caller("ops@example.com"), validSubscription("https://push.example.com/a"))
	sender.fail["https://push.example.com/a"] = errors.New("503 service unavailable")

	delivered := make(chan int, 2)
	svc.NotifyAsync([]string{"ops@example.com"}, service.Notification{Title: "hi"}, func(n int) { delivered <- n })
	svc.NotifyAsync(nil, service.Notification{Title: "hi"}, func(n int) { delivered <- n })
	svc.NotifyAsync([]string{"ops@example.com"}, service.Notification{Title: "hi"}, nil)
	svc.Wait()

	for i := 0; i < 2; i++ {
		if n := <-delivered; n != 0 {
			t.Fatalf("done(%d), want done(0)", n)
		}
	}
}

func TestSubscribeAndOwnershipSurfaceAStoreFailure(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()
	repo.err = errors.New("disk read failed")

	if err := svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/a")); err == nil {
		t.Fatal("Subscribe() ignored a failed read of the existing devices")
	}
	if _, err := svc.OwnsSubscription(ctx, caller("ops@example.com"), "https://push.example.com/a"); err == nil {
		t.Fatal("OwnsSubscription() reported an answer it could not read")
	}
	if _, err := svc.OwnsSubscription(ctx, caller(" "), "https://push.example.com/a"); !errors.Is(err, push.ErrInvalidIdentity) {
		t.Fatalf("OwnsSubscription() without an email error = %v, want ErrInvalidIdentity", err)
	}
}

// User removal through the service reaches the real file store, the way the
// wiring connects them, even with push switched off.
func TestUnsubscribeAllRemovesTheUsersFileFromDisk(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	_ = store.Save(ctx, "ops@example.com", validSubscription("https://push.example.com/a"))
	_ = store.Save(ctx, "other@example.com", validSubscription("https://push.example.com/b"))

	if err := service.New(store, nil).UnsubscribeAll(ctx, "Ops@Example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(subscriptionsFile(dir, "ops@example.com")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed user's file = %v, want it gone", err)
	}
	if stored, _ := store.List(ctx, "other@example.com"); len(stored) != 1 {
		t.Fatal("removing one user dropped another user's device")
	}
}
