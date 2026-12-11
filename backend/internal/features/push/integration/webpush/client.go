// Package webpush delivers the push service's notifications through the
// standards-based Web Push implementation provided by
// github.com/SherClockHolmes/webpush-go. Protocol cryptography and VAPID
// signing stay in that dependency; this package owns Remote-specific endpoint
// safety, timeouts, and response handling.
package webpush

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	protocol "github.com/SherClockHolmes/webpush-go"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
)

var _ service.Sender = (*Client)(nil)

// Client sends encrypted notifications to push services on behalf of one
// application server identity. It implements service.Sender.
type Client struct {
	key        VAPIDKey
	subscriber string
	http       HTTPClient
}

// HTTPClient sends one HTTP request. *http.Client satisfies it; the wiring
// passes NewSafeHTTPClient, which only reaches public addresses.
type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

// NewClient binds a VAPID key pair to a contact subject (an email address or
// HTTPS URL identifying whoever runs this server), sending through
// httpClient.
func NewClient(key VAPIDKey, subject string, httpClient HTTPClient) (*Client, error) {
	if !key.valid() {
		return nil, errors.New("vapid key is not initialized")
	}
	subscriber, err := normalizeSubscriber(subject)
	if err != nil {
		return nil, err
	}
	if httpClient == nil {
		return nil, errors.New("web push http client is required")
	}
	return &Client{key: key, subscriber: subscriber, http: httpClient}, nil
}

// PublicKey is the applicationServerKey browsers need to subscribe.
func (c *Client) PublicKey() string { return c.key.PublicKeyBase64() }

// Send delegates encryption and VAPID signing to webpush-go, then translates
// the push service response into the errors understood by the push service:
// push.ErrGone for an endpoint the push service has retired. An urgent
// notification is delivered with high urgency and a short time to live.
func (c *Client) Send(ctx context.Context, subscription service.Subscription, payload []byte, urgent bool) error {
	endpoint := strings.TrimSpace(subscription.Endpoint)
	if err := validateEndpointURL(endpoint); err != nil {
		return err
	}

	urgency := protocol.UrgencyNormal
	ttl := push.DeliveryTTL
	if urgent {
		urgency = protocol.UrgencyHigh
		ttl = push.UrgentDeliveryTTL
	}

	response, err := protocol.SendNotificationWithContext(
		ctx,
		payload,
		&protocol.Subscription{
			Endpoint: endpoint,
			Keys: protocol.Keys{
				P256dh: strings.TrimSpace(subscription.P256dh),
				Auth:   strings.TrimSpace(subscription.Auth),
			},
		},
		&protocol.Options{
			HTTPClient:      c.http,
			Subscriber:      c.subscriber,
			TTL:             int(ttl.Seconds()),
			Urgency:         urgency,
			VAPIDPublicKey:  c.key.PublicKeyBase64(),
			VAPIDPrivateKey: c.key.PrivateKeyBase64(),
		},
	)
	if err != nil {
		return fmt.Errorf("send push: %w", err)
	}
	defer response.Body.Close()
	// Drain enough to let the connection be reused, and to quote the failure
	// without logging an unbounded response from a third party.
	detail, _ := io.ReadAll(io.LimitReader(response.Body, push.MaxResponseDetailBytes))

	switch {
	case response.StatusCode >= 200 && response.StatusCode < 300:
		return nil
	case response.StatusCode == http.StatusNotFound, response.StatusCode == http.StatusGone:
		return push.ErrGone
	default:
		return fmt.Errorf(
			"push service returned %s: %s",
			response.Status,
			strings.TrimSpace(string(detail)),
		)
	}
}
