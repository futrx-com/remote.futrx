package tests

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
)

func TestSubscribeStoresADeviceAgainstTheNormalizedEmail(t *testing.T) {
	svc, repo, _ := newTestService()

	if err := svc.Subscribe(context.Background(), caller("  Ops@Example.COM "), validSubscription("https://push.example.com/a")); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	stored, err := repo.List(context.Background(), "ops@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 {
		t.Fatalf("stored %d subscriptions, want 1", len(stored))
	}
	if stored[0].CreatedAt == 0 {
		t.Fatal("subscription was stored without a creation timestamp")
	}
}

func TestSubscribeRejectsMalformedRegistrations(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	insecure := validSubscription("http://push.example.com/a")
	if err := svc.Subscribe(ctx, caller("ops@example.com"), insecure); !errors.Is(err, push.ErrInvalidEndpoint) {
		t.Fatalf("http endpoint: err = %v, want ErrInvalidEndpoint", err)
	}

	shortKey := validSubscription("https://push.example.com/a")
	shortKey.P256dh = "too-short"
	if err := svc.Subscribe(ctx, caller("ops@example.com"), shortKey); !errors.Is(err, push.ErrInvalidKeys) {
		t.Fatalf("short p256dh: err = %v, want ErrInvalidKeys", err)
	}

	if err := svc.Subscribe(ctx, caller("  "), validSubscription("https://push.example.com/a")); !errors.Is(err, push.ErrInvalidIdentity) {
		t.Fatalf("blank email: err = %v, want ErrInvalidIdentity", err)
	}
}

func TestSubscribeTreatsAKnownEndpointAsARefreshNotANewDevice(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()

	for i := 0; i < push.MaxSubscriptionsPerUser; i++ {
		endpoint := "https://push.example.com/" + string(rune('a'+i))
		if err := svc.Subscribe(ctx, caller("ops@example.com"), validSubscription(endpoint)); err != nil {
			t.Fatalf("subscribe %d: %v", i, err)
		}
	}

	// At the cap: a fresh device is refused...
	err := svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/overflow"))
	if !errors.Is(err, push.ErrTooManySubscription) {
		t.Fatalf("err = %v, want ErrTooManySubscription", err)
	}
	// ...but re-registering one we already hold still succeeds.
	if err := svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/a")); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	stored, _ := repo.List(ctx, "ops@example.com")
	if len(stored) != push.MaxSubscriptionsPerUser {
		t.Fatalf("stored %d subscriptions, want %d", len(stored), push.MaxSubscriptionsPerUser)
	}
}

func TestNotifyReachesEveryDeviceOfEveryRecipientOnce(t *testing.T) {
	svc, _, sender := newTestService()
	ctx := context.Background()

	_ = svc.Subscribe(ctx, caller("a@example.com"), validSubscription("https://push.example.com/a1"))
	_ = svc.Subscribe(ctx, caller("a@example.com"), validSubscription("https://push.example.com/a2"))
	_ = svc.Subscribe(ctx, caller("b@example.com"), validSubscription("https://push.example.com/b1"))

	// The same recipient listed twice — a project member who is also an
	// admin — must not be notified twice.
	delivered := svc.Notify(ctx, []string{"a@example.com", "B@example.com", "a@example.com"}, service.Notification{
		Kind:   push.KindQuestion,
		ChatID: "beefcafe",
		Title:  "The agent is asking a question",
		Urgent: true,
	})

	got := sender.endpoints()
	if len(got) != 3 || delivered != 3 {
		t.Fatalf("delivered %d to %v, want three endpoints", delivered, got)
	}
	if !sender.urgent[0] {
		t.Fatal("an urgent notification was sent without the urgent flag")
	}

	var payload service.Notification
	if err := json.Unmarshal(sender.payloads[0], &payload); err != nil {
		t.Fatalf("payload is not valid json: %v", err)
	}
	if payload.ChatID != "beefcafe" || payload.Kind != push.KindQuestion {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestNotifyPrunesSubscriptionsThePushServiceRetired(t *testing.T) {
	svc, repo, sender := newTestService()
	ctx := context.Background()

	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/live"))
	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/dead"))
	sender.fail["https://push.example.com/dead"] = push.ErrGone

	svc.Notify(ctx, []string{"ops@example.com"}, service.Notification{Title: "hi"})

	stored, _ := repo.List(ctx, "ops@example.com")
	if len(stored) != 1 || stored[0].Endpoint != "https://push.example.com/live" {
		t.Fatalf("stored = %+v, want only the live endpoint", stored)
	}
}

func TestNotifyKeepsSubscriptionsAfterATransientFailure(t *testing.T) {
	svc, repo, sender := newTestService()
	ctx := context.Background()

	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/a"))
	sender.fail["https://push.example.com/a"] = errors.New("503 service unavailable")

	svc.Notify(ctx, []string{"ops@example.com"}, service.Notification{Title: "hi"})

	stored, _ := repo.List(ctx, "ops@example.com")
	if len(stored) != 1 {
		t.Fatal("a transient push failure dropped the subscription")
	}
}

func TestNotifyRecordsWhenADeviceLastAcceptedOne(t *testing.T) {
	svc, repo, _ := newTestService()
	ctx := context.Background()
	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/a"))

	svc.Notify(ctx, []string{"ops@example.com"}, service.Notification{Title: "hi"})

	stored, _ := repo.List(ctx, "ops@example.com")
	if len(stored) != 1 || stored[0].LastSentAt == 0 {
		t.Fatalf("stored = %+v, want the delivery time recorded", stored)
	}
}

func TestNotifyAsyncDeliversWithoutBlockingTheCaller(t *testing.T) {
	svc, _, sender := newTestService()
	_ = svc.Subscribe(context.Background(), caller("ops@example.com"), validSubscription("https://push.example.com/a"))

	delivered := make(chan int, 1)
	svc.NotifyAsync([]string{"ops@example.com"}, service.Notification{Title: "hi"}, func(n int) { delivered <- n })
	svc.Wait()

	if len(sender.endpoints()) != 1 || <-delivered != 1 {
		t.Fatal("async notification was not delivered")
	}
}

func TestADisabledServiceIsInertRatherThanFatal(t *testing.T) {
	svc := service.New(nil, nil)
	ctx := context.Background()

	if svc.Enabled() {
		t.Fatal("service without a sender reported itself enabled")
	}
	status, err := svc.Status(ctx, caller("ops@example.com"))
	if err != nil || status != (service.Status{}) {
		t.Fatalf("status = %+v, %v; want disabled with no public key", status, err)
	}
	if err := svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/a")); !errors.Is(err, push.ErrDisabled) {
		t.Fatalf("err = %v, want ErrDisabled", err)
	}
	if err := svc.Unsubscribe(ctx, caller("ops@example.com"), "https://push.example.com/a"); !errors.Is(err, push.ErrDisabled) {
		t.Fatalf("unsubscribe err = %v, want ErrDisabled", err)
	}
	if err := svc.SendTest(ctx, caller("ops@example.com")); !errors.Is(err, push.ErrDisabled) {
		t.Fatalf("send test err = %v, want ErrDisabled", err)
	}
	if owns, err := svc.OwnsSubscription(ctx, caller("ops@example.com"), "https://push.example.com/a"); err != nil || owns {
		t.Fatalf("owns = %v, %v; want false", owns, err)
	}
	if err := svc.UnsubscribeAll(ctx, "ops@example.com"); err != nil {
		t.Fatalf("unsubscribe all without a store: %v", err)
	}
	// Fan-out is a no-op rather than a panic, so callers need no guard.
	if delivered := svc.Notify(ctx, []string{"ops@example.com"}, service.Notification{Title: "hi"}); delivered != 0 {
		t.Fatalf("delivered = %d, want 0", delivered)
	}
	done := -1
	svc.NotifyAsync([]string{"ops@example.com"}, service.Notification{Title: "hi"}, func(n int) { done = n })
	svc.Wait()
	if done != 0 {
		t.Fatalf("done = %d, want 0", done)
	}

	var missing *service.Service
	missing.Wait()
	if missing.Enabled() {
		t.Fatal("a nil service reported itself enabled")
	}
}

func TestStatusReportsTheKeyAndWhetherThisAccountIsReachable(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	status, err := svc.Status(ctx, caller("ops@example.com"))
	if err != nil || !status.Enabled || status.PublicKey != "test-public-key" || status.Subscribed {
		t.Fatalf("status = %+v, %v; want enabled, keyed, not subscribed", status, err)
	}
	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/a"))
	if status, err := svc.Status(ctx, caller("OPS@example.com")); err != nil || !status.Subscribed {
		t.Fatalf("status = %+v, %v; want subscribed", status, err)
	}
}

func TestStatusSurfacesAStoreFailure(t *testing.T) {
	svc, repo, _ := newTestService()
	repo.err = errors.New("disk on fire")

	if _, err := svc.Status(context.Background(), caller("ops@example.com")); err == nil {
		t.Fatal("a failed store read was reported as a status")
	}
}

func TestUnsubscribeIsIdempotent(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/a"))
	for i := 0; i < 2; i++ {
		if err := svc.Unsubscribe(ctx, caller("ops@example.com"), "https://push.example.com/a"); err != nil {
			t.Fatalf("unsubscribe %d: %v", i, err)
		}
	}
	if status, _ := svc.Status(ctx, caller("ops@example.com")); status.Subscribed {
		t.Fatal("subscription survived unsubscribe")
	}
	if err := svc.Unsubscribe(ctx, caller("ops@example.com"), "  "); !errors.Is(err, push.ErrInvalidEndpoint) {
		t.Fatalf("blank endpoint: err = %v, want ErrInvalidEndpoint", err)
	}
	if err := svc.Unsubscribe(ctx, caller(""), "https://push.example.com/a"); !errors.Is(err, push.ErrInvalidIdentity) {
		t.Fatalf("blank email: err = %v, want ErrInvalidIdentity", err)
	}
}

func TestOwnsSubscriptionChecksTheExactEndpointForThisAccount(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()
	_ = svc.Subscribe(ctx, caller("first@example.com"), validSubscription("https://push.example.com/device"))

	if owns, err := svc.OwnsSubscription(ctx, caller("first@example.com"), "https://push.example.com/device"); err != nil || !owns {
		t.Fatalf("first account ownership = %v, %v; want true", owns, err)
	}
	if owns, err := svc.OwnsSubscription(ctx, caller("second@example.com"), "https://push.example.com/device"); err != nil || owns {
		t.Fatalf("second account ownership = %v, %v; want false", owns, err)
	}
	if _, err := svc.OwnsSubscription(ctx, caller("first@example.com"), " "); !errors.Is(err, push.ErrInvalidEndpoint) {
		t.Fatalf("blank endpoint: err = %v, want ErrInvalidEndpoint", err)
	}
}

func TestSendTestNotifiesOnlyTheCallersDevices(t *testing.T) {
	svc, _, sender := newTestService()
	ctx := context.Background()
	_ = svc.Subscribe(ctx, caller("ops@example.com"), validSubscription("https://push.example.com/mine"))
	_ = svc.Subscribe(ctx, caller("other@example.com"), validSubscription("https://push.example.com/theirs"))

	if err := svc.SendTest(ctx, caller("ops@example.com")); err != nil {
		t.Fatal(err)
	}
	if got := sender.endpoints(); len(got) != 1 || got[0] != "https://push.example.com/mine" {
		t.Fatalf("delivered to %v, want only the caller's device", got)
	}
	var payload service.Notification
	if err := json.Unmarshal(sender.payloads[0], &payload); err != nil {
		t.Fatal(err)
	}
	if payload != (service.Notification{
		Kind:  push.KindTest,
		Title: push.TestNotificationTitle,
		Body:  push.TestNotificationBody,
		Tag:   push.TestNotificationTag,
	}) {
		t.Fatalf("payload = %+v", payload)
	}
}

// User removal goes through the service, and it has to work even when push
// is switched off: the devices are still on disk.
func TestUnsubscribeAllForgetsEveryDeviceEvenWhenDisabled(t *testing.T) {
	repo := newMemoryRepo()
	ctx := context.Background()
	_ = repo.Save(ctx, "ops@example.com", validSubscription("https://push.example.com/a"))
	_ = repo.Save(ctx, "ops@example.com", validSubscription("https://push.example.com/b"))
	_ = repo.Save(ctx, "other@example.com", validSubscription("https://push.example.com/c"))
	svc := service.New(repo, nil)

	for i := 0; i < 2; i++ {
		if err := svc.UnsubscribeAll(ctx, " OPS@example.com"); err != nil {
			t.Fatalf("unsubscribe all %d: %v", i, err)
		}
	}
	if stored, _ := repo.List(ctx, "ops@example.com"); len(stored) != 0 {
		t.Fatalf("stored = %+v, want none", stored)
	}
	if stored, _ := repo.List(ctx, "other@example.com"); len(stored) != 1 {
		t.Fatal("removing one account dropped another account's device")
	}
	if err := svc.UnsubscribeAll(ctx, "  "); !errors.Is(err, push.ErrInvalidIdentity) {
		t.Fatalf("blank email: err = %v, want ErrInvalidIdentity", err)
	}
	repo.err = errors.New("disk full")
	if err := svc.UnsubscribeAll(ctx, "ops@example.com"); err == nil {
		t.Fatal("a store failure was swallowed")
	}
}
