package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/push"
)

// notificationDispatcher owns notification encoding, fan-out, endpoint
// retirement, and the lifecycle of background deliveries.
type notificationDispatcher struct {
	repo   Repository
	sender Sender
	now    func() time.Time
	// live hands a notification to the recipient's connected apps and reports
	// whether one took it. It is nil when there are none to reach.
	live func(email string, notification Notification) bool

	// wg lets tests (and a future graceful shutdown) wait for in-flight
	// deliveries that were started in the background.
	wg sync.WaitGroup
}

// newNotificationDispatcher returns a dispatcher that delivers through sender
// and records deliveries in repo.
func newNotificationDispatcher(repo Repository, sender Sender) notificationDispatcher {
	return notificationDispatcher{repo: repo, sender: sender, now: time.Now}
}

// notify reports how many devices accepted the notification.
func (d *notificationDispatcher) notify(
	ctx context.Context,
	recipients []string,
	notification Notification,
) int {
	payload, err := json.Marshal(notification)
	if err != nil {
		log.Printf("push: encode notification: %v", err)
		return 0
	}
	delivered := 0

	for _, email := range dedupeEmails(recipients) {
		if d.live != nil && d.live(email, notification) {
			delivered++
		}
		subscriptions, err := d.repo.List(ctx, email)
		if err != nil {
			log.Printf("push: list subscriptions: %v", err)
			continue
		}
		for _, subscription := range subscriptions {
			if d.deliver(ctx, email, subscription, payload, notification.Urgent) {
				delivered++
			}
		}
	}
	return delivered
}

// notifyAsync runs notify on its own goroutine, bounded by DeliveryTimeout,
// and hands the delivered count to done.
func (d *notificationDispatcher) notifyAsync(
	recipients []string,
	notification Notification,
	done func(delivered int),
) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), push.DeliveryTimeout)
		defer cancel()
		delivered := d.notify(ctx, recipients, notification)
		if done != nil {
			done(delivered)
		}
	}()
}

// wait blocks until every background delivery has finished.
func (d *notificationDispatcher) wait() {
	d.wg.Wait()
}

// deliver sends payload to one device and reports whether it was accepted. A
// device the push service has retired is forgotten.
func (d *notificationDispatcher) deliver(
	ctx context.Context,
	email string,
	subscription push.Subscription,
	payload []byte,
	urgent bool,
) bool {
	err := d.sender.Send(ctx, subscription, payload, urgent)
	switch {
	case err == nil:
		if subscription.IsExpo() {
			return true
		}
		subscription.LastSentAt = d.now().UnixMilli()
		if saveErr := d.repo.Save(ctx, email, subscription); saveErr != nil {
			log.Printf("push: record delivery: %v", saveErr)
		}
		return true
	case errors.Is(err, push.ErrGone):
		// The browser dropped this registration. Forget it so the next
		// fan-out is not slowed down by a dead endpoint.
		if deleteErr := d.repo.Delete(ctx, email, subscription.Endpoint); deleteErr != nil {
			log.Printf("push: prune retired subscription: %v", deleteErr)
		}
	default:
		if subscription.IsExpo() {
			log.Printf("push: native delivery: %v", err)
		} else {
			log.Printf("push: deliver to %s: %v", endpointHost(subscription.Endpoint), err)
		}
	}
	return false
}

// testDevice sends a test payload through one registered transport.
func (d *notificationDispatcher) testDevice(ctx context.Context, email string, device push.Subscription) error {
	payload, err := json.Marshal(Notification{
		Kind: push.KindTest, Title: push.TestNotificationTitle, Body: push.TestNotificationBody, Tag: push.TestNotificationTag,
	})
	if err != nil {
		return err
	}
	if !d.deliver(ctx, email, device, payload, false) {
		return errors.New("the notification provider could not deliver to this device")
	}
	return nil
}

// dedupeEmails normalizes emails and drops blanks and repeats, keeping the
// first occurrence's order.
func dedupeEmails(emails []string) []string {
	seen := make(map[string]struct{}, len(emails))
	out := make([]string, 0, len(emails))
	for _, email := range emails {
		email = push.NormalizeEmail(email)
		if email == "" {
			continue
		}
		if _, ok := seen[email]; ok {
			continue
		}
		seen[email] = struct{}{}
		out = append(out, email)
	}
	return out
}

// endpointHost keeps push-service hostnames in logs without the subscription
// id, which is a bearer capability to notify that device.
func endpointHost(endpoint string) string {
	trimmed := strings.TrimPrefix(endpoint, "https://")
	if index := strings.IndexByte(trimmed, '/'); index >= 0 {
		return trimmed[:index]
	}
	return trimmed
}
