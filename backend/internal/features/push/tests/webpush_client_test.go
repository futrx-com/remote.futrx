package tests

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	protocol "github.com/SherClockHolmes/webpush-go"

	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/integration/webpush"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
)

type doerFunc func(*http.Request) (*http.Response, error)

func (function doerFunc) Do(request *http.Request) (*http.Response, error) {
	return function(request)
}

// capture is an HTTP client that records the request it is sent and answers
// 201 Created.
func capture(delivered **http.Request, body *[]byte) doerFunc {
	return func(request *http.Request) (*http.Response, error) {
		*delivered = request
		*body, _ = io.ReadAll(request.Body)
		return response(http.StatusCreated, ""), nil
	}
}

func TestSendDelegatesProtocolAndBuildsExpectedRequest(t *testing.T) {
	key := testVAPIDKey(t)
	subscription := testSubscription(t, "https://push.example.com/device/abc")
	payload := []byte(`{"title":"Agent needs you"}`)

	var delivered *http.Request
	var encrypted []byte
	client, err := webpush.NewClient(key, "ops@example.com", capture(&delivered, &encrypted))
	if err != nil {
		t.Fatal(err)
	}
	if client.PublicKey() != key.PublicKeyBase64() {
		t.Fatalf("PublicKey() = %q, want the VAPID public key", client.PublicKey())
	}

	if err := client.Send(context.Background(), subscription, payload, true); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if delivered == nil {
		t.Fatal("protocol implementation did not execute the HTTP request")
	}
	if delivered.Method != http.MethodPost || delivered.URL.String() != subscription.Endpoint {
		t.Fatalf("request = %s %s", delivered.Method, delivered.URL)
	}
	if len(encrypted) == 0 || bytes.Contains(encrypted, payload) {
		t.Fatal("request body was empty or exposed the plaintext payload")
	}
	// An urgent notification is a question the run is parked on: deliver it
	// now, and not at all once it is an hour old.
	for name, want := range map[string]string{
		"Content-Encoding": "aes128gcm",
		"Content-Type":     "application/octet-stream",
		"TTL":              "3600",
		"Urgency":          "high",
		"Topic":            "",
	} {
		if got := delivered.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	assertVAPIDSubject(t, delivered.Header.Get("Authorization"), "mailto:ops@example.com")
}

func TestSendDeliversOrdinaryNotificationsAtNormalUrgency(t *testing.T) {
	var delivered *http.Request
	var encrypted []byte
	client, err := webpush.NewClient(testVAPIDKey(t), "ops@example.com", capture(&delivered, &encrypted))
	if err != nil {
		t.Fatal(err)
	}

	if err := client.Send(context.Background(), testSubscription(t, "https://push.example.com/device"), []byte("{}"), false); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if got := delivered.Header.Get("TTL"); got != "43200" {
		t.Errorf("TTL = %q, want 43200 (12 hours)", got)
	}
	if got := delivered.Header.Get("Urgency"); got != "normal" {
		t.Errorf("Urgency = %q, want normal", got)
	}
}

func TestSendReportsRetiredSubscriptionsAsGone(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			client, err := webpush.NewClient(testVAPIDKey(t), "ops@example.com", doerFunc(func(*http.Request) (*http.Response, error) {
				return response(status, ""), nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			err = client.Send(context.Background(), testSubscription(t, "https://push.example.com/device"), []byte("{}"), false)
			if !errors.Is(err, push.ErrGone) {
				t.Fatalf("Send() error = %v, want ErrGone", err)
			}
		})
	}
}

func TestSendSurfacesOtherPushServiceFailures(t *testing.T) {
	client, err := webpush.NewClient(testVAPIDKey(t), "ops@example.com", doerFunc(func(*http.Request) (*http.Response, error) {
		return response(http.StatusTooManyRequests, "slow down"), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	err = client.Send(context.Background(), testSubscription(t, "https://push.example.com/device"), []byte("{}"), false)
	if err == nil || errors.Is(err, push.ErrGone) || !strings.Contains(err.Error(), "slow down") {
		t.Fatalf("Send() error = %v, want ordinary failure with response detail", err)
	}
}

func TestSendQuotesABoundedResponse(t *testing.T) {
	client, err := webpush.NewClient(testVAPIDKey(t), "ops@example.com", doerFunc(func(*http.Request) (*http.Response, error) {
		return response(http.StatusInternalServerError, strings.Repeat("x", 4*push.MaxResponseDetailBytes)), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	err = client.Send(context.Background(), testSubscription(t, "https://push.example.com/device"), []byte("{}"), false)
	if err == nil || strings.Count(err.Error(), "x") != push.MaxResponseDetailBytes {
		t.Fatalf("Send() error = %v, want the first %d bytes of the response", err, push.MaxResponseDetailBytes)
	}
}

func TestSendRejectsOversizedPayloadBeforeHTTP(t *testing.T) {
	called := false
	client, err := webpush.NewClient(testVAPIDKey(t), "ops@example.com", doerFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return response(http.StatusCreated, ""), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	err = client.Send(
		context.Background(),
		testSubscription(t, "https://push.example.com/device"),
		bytes.Repeat([]byte("x"), 5000),
		false,
	)
	if !errors.Is(err, protocol.ErrMaxPadExceeded) {
		t.Fatalf("Send() error = %v, want ErrMaxPadExceeded", err)
	}
	if called {
		t.Fatal("oversized payload reached HTTP client")
	}
}

func TestSendRejectsUnsafeEndpointBeforeHTTP(t *testing.T) {
	for _, endpoint := range []string{
		"http://push.example.com/device",
		"https://localhost/device",
		"https://127.0.0.1/device",
		"https://10.0.0.1/device",
		"https://100.64.0.1/device",
		"https://[2001:db8::1]/device",
		"https://user:password@push.example.com/device",
		"https://push.example.com/" + strings.Repeat("x", push.MaxEndpointLength),
	} {
		t.Run(endpoint, func(t *testing.T) {
			called := false
			client, err := webpush.NewClient(testVAPIDKey(t), "ops@example.com", doerFunc(func(*http.Request) (*http.Response, error) {
				called = true
				return response(http.StatusCreated, ""), nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			err = client.Send(context.Background(), testSubscription(t, endpoint), []byte("{}"), false)
			if err == nil {
				t.Fatal("Send() accepted an unsafe endpoint")
			}
			if called {
				t.Fatal("unsafe endpoint reached HTTP client")
			}
		})
	}
}

func TestNewClientRequiresAKeyAndAnHTTPClient(t *testing.T) {
	doer := doerFunc(func(*http.Request) (*http.Response, error) { return response(http.StatusCreated, ""), nil })
	if _, err := webpush.NewClient(webpush.VAPIDKey{}, "ops@example.com", doer); err == nil {
		t.Fatal("NewClient() accepted an uninitialized key")
	}
	if _, err := webpush.NewClient(testVAPIDKey(t), "ops@example.com", nil); err == nil {
		t.Fatal("NewClient() accepted no HTTP client")
	}
}

func testVAPIDKey(t *testing.T) webpush.VAPIDKey {
	t.Helper()
	key, err := webpush.GenerateVAPIDKey()
	if err != nil {
		t.Fatalf("GenerateVAPIDKey() error = %v", err)
	}
	return key
}

func testSubscription(t *testing.T, endpoint string) service.Subscription {
	t.Helper()
	privateKey, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate subscription key: %v", err)
	}
	return service.Subscription{
		Endpoint: endpoint,
		P256dh:   base64.RawURLEncoding.EncodeToString(privateKey.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
	}
}

func response(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

func assertVAPIDSubject(t *testing.T, authorization, want string) {
	t.Helper()
	token, ok := strings.CutPrefix(authorization, "vapid t=")
	if !ok {
		t.Fatalf("Authorization = %q", authorization)
	}
	token, _, ok = strings.Cut(token, ", k=")
	if !ok {
		t.Fatalf("Authorization = %q", authorization)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("VAPID token has %d segments", len(parts))
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode VAPID claims: %v", err)
	}
	claims := map[string]any{}
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatalf("parse VAPID claims: %v", err)
	}
	if claims["sub"] != want {
		t.Fatalf("VAPID subject = %v, want %q", claims["sub"], want)
	}
}
