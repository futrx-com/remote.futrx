package tests

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
)

func TestSubscriptionValidateAcceptsBrowserSubscription(t *testing.T) {
	subscription := validBrowserSubscription(t)
	subscription.Endpoint = "  https://fcm.googleapis.com/fcm/send/device-token  "
	subscription.UserAgent = strings.Repeat("x", 300)

	if err := subscription.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if subscription.Endpoint != "https://fcm.googleapis.com/fcm/send/device-token" {
		t.Fatalf("Endpoint = %q", subscription.Endpoint)
	}
	if len(subscription.UserAgent) != push.MaxUserAgentLength {
		t.Fatalf("UserAgent length = %d, want %d", len(subscription.UserAgent), push.MaxUserAgentLength)
	}
}

func TestSubscriptionValidateRejectsUnsafeEndpoints(t *testing.T) {
	for _, endpoint := range []string{
		"http://push.example.com/device",
		"https://localhost/device",
		"https://push.localhost/device",
		"https://127.0.0.1/device",
		"https://10.0.0.1/device",
		"https://[::1]/device",
		"https://user:password@push.example.com/device",
		"https://push.example.com/device#fragment",
		"https://push.example.com/" + strings.Repeat("x", push.MaxEndpointLength),
	} {
		t.Run(endpoint, func(t *testing.T) {
			subscription := validBrowserSubscription(t)
			subscription.Endpoint = endpoint
			if err := subscription.Validate(); !errors.Is(err, push.ErrInvalidEndpoint) {
				t.Fatalf("Validate() error = %v, want ErrInvalidEndpoint", err)
			}
		})
	}
}

func TestSubscriptionValidateRejectsMalformedKeys(t *testing.T) {
	tests := []func(*service.Subscription){
		func(subscription *service.Subscription) { subscription.P256dh = "not-base64" },
		func(subscription *service.Subscription) {
			subscription.P256dh = base64.RawURLEncoding.EncodeToString(make([]byte, 65))
		},
		func(subscription *service.Subscription) {
			subscription.Auth = base64.RawURLEncoding.EncodeToString(make([]byte, 15))
		},
		func(subscription *service.Subscription) { subscription.Auth = "not-base64" },
	}
	for index, mutate := range tests {
		t.Run(string(rune('a'+index)), func(t *testing.T) {
			subscription := validBrowserSubscription(t)
			mutate(&subscription)
			if err := subscription.Validate(); !errors.Is(err, push.ErrInvalidKeys) {
				t.Fatalf("Validate() error = %v, want ErrInvalidKeys", err)
			}
		})
	}
}

func validBrowserSubscription(t *testing.T) service.Subscription {
	t.Helper()
	privateKey, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate subscription key: %v", err)
	}
	return service.Subscription{
		Endpoint: "https://push.example.com/device",
		P256dh:   base64.RawURLEncoding.EncodeToString(privateKey.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
	}
}
