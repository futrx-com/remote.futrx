package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/push"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/transport"
)

// browserSubscriptionJSON is exactly what PushSubscription.toJSON() serializes
// in a browser, including the expirationTime field the backend ignores.
const browserSubscriptionJSON = `{
  "endpoint": "https://fcm.googleapis.com/fcm/send/abc123",
  "expirationTime": null,
  "keys": {
    "p256dh": "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU",
    "auth": "AAAAAAAAAAAAAAAAAAAAAA"
  }
}`

// signedIn is the caller the auth middleware would have recorded.
const signedIn = "ops@example.com"

// pushAPI serves the push routes over one service and presence tracker.
type pushAPI struct {
	mux      *http.ServeMux
	repo     *memoryRepo
	sender   *recordingSender
	presence *service.Presence
}

func newPushAPI() *pushAPI {
	svc, repo, sender := newTestService()
	return newPushAPIFor(svc, repo, sender)
}

func newPushAPIFor(svc *service.Service, repo *memoryRepo, sender *recordingSender) *pushAPI {
	presence := service.NewPresence(time.Now)
	mux := http.NewServeMux()
	transport.New(svc, presence).RegisterRoutes(mux)
	return &pushAPI{mux: mux, repo: repo, sender: sender, presence: presence}
}

// send serves one request from the signed-in caller and returns the response.
func (a *pushAPI) send(method, path, body string) *httptest.ResponseRecorder {
	return a.sendAs(&coreaccess.Caller{Email: signedIn}, method, path, body, "")
}

// sendAs serves one request from caller, or with no caller when it is nil.
func (a *pushAPI) sendAs(caller *coreaccess.Caller, method, path, body, userAgent string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if userAgent != "" {
		request.Header.Set("User-Agent", userAgent)
	}
	if caller != nil {
		request = request.WithContext(coretransport.WithCaller(request.Context(), *caller))
	}
	recorder := httptest.NewRecorder()
	a.mux.ServeHTTP(recorder, request)
	return recorder
}

// errorMessage decodes an {"error": ...} response body.
func errorMessage(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", recorder.Body, err)
	}
	return body.Error
}

func TestPushConfigAdvertisesTheServerKey(t *testing.T) {
	api := newPushAPI()

	response := api.send(http.MethodGet, push.ConfigRoute, "")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	if got := response.Body.String(); got != "{\"enabled\":true,\"publicKey\":\"test-public-key\",\"subscribed\":false}\n" {
		t.Fatalf("body = %s; want enabled with the key and no subscription yet", got)
	}
}

func TestPushConfigReportsADisabledServerWithoutFailing(t *testing.T) {
	api := newPushAPIFor(service.New(nil, nil), nil, nil)

	response := api.send(http.MethodGet, push.ConfigRoute, "")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 so the UI can explain why", response.Code)
	}
	if got := response.Body.String(); got != "{\"enabled\":false,\"subscribed\":false}\n" {
		t.Fatalf("body = %s", got)
	}
}

func TestPushConfigReportsAStoreFailure(t *testing.T) {
	api := newPushAPI()
	api.repo.err = fmt.Errorf("disk on fire")

	response := api.send(http.MethodGet, push.ConfigRoute, "")

	if response.Code != http.StatusInternalServerError || errorMessage(t, response) != "disk on fire" {
		t.Fatalf("response = %d %s, want 500 with the error", response.Code, response.Body)
	}
}

func TestSubscribeAcceptsABrowserSubscriptionVerbatim(t *testing.T) {
	api := newPushAPI()

	response := api.sendAs(&coreaccess.Caller{Email: signedIn}, http.MethodPost, push.SubscriptionsRoute, browserSubscriptionJSON, "Mozilla/5.0 (iPhone)")

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
	stored, _ := api.repo.List(context.Background(), signedIn)
	if len(stored) != 1 {
		t.Fatalf("stored %d subscriptions", len(stored))
	}
	if stored[0].Endpoint != "https://fcm.googleapis.com/fcm/send/abc123" {
		t.Fatalf("endpoint = %q", stored[0].Endpoint)
	}
	// The nested keys object is where browsers put these; flattening it wrong
	// would store empty keys and every push would fail to encrypt.
	if stored[0].P256dh == "" || stored[0].Auth == "" {
		t.Fatalf("keys were not read out of the nested object: %+v", stored[0])
	}
	if stored[0].UserAgent != "Mozilla/5.0 (iPhone)" {
		t.Fatalf("user agent = %q", stored[0].UserAgent)
	}

	// Config now reports this account as reachable.
	config := api.send(http.MethodGet, push.ConfigRoute, "")
	var body struct {
		Subscribed bool `json:"subscribed"`
	}
	_ = json.NewDecoder(config.Body).Decode(&body)
	if !body.Subscribed {
		t.Fatal("config did not report the registered device")
	}
}

func TestSubscribeRejectsAMalformedRegistration(t *testing.T) {
	api := newPushAPI()

	response := api.send(
		http.MethodPost,
		push.SubscriptionsRoute,
		`{"endpoint":"http://insecure.example.com/x","keys":{"p256dh":"x","auth":"y"}}`,
	)

	if response.Code != http.StatusBadRequest || errorMessage(t, response) != push.ErrInvalidEndpoint.Error() {
		t.Fatalf("response = %d %s, want 400 invalid endpoint", response.Code, response.Body)
	}

	response = api.send(http.MethodPost, push.SubscriptionsRoute, `{"endpoint":`)
	if response.Code != http.StatusBadRequest || errorMessage(t, response) != "invalid json" {
		t.Fatalf("response = %d %s, want 400 invalid json", response.Code, response.Body)
	}
}

func TestSubscribeRefusesADeviceOverTheCap(t *testing.T) {
	api := newPushAPI()
	for i := 0; i < push.MaxSubscriptionsPerUser; i++ {
		_ = api.repo.Save(context.Background(), signedIn, validSubscription(fmt.Sprintf("https://push.example.com/%d", i)))
	}

	response := api.send(http.MethodPost, push.SubscriptionsRoute, browserSubscriptionJSON)

	if response.Code != http.StatusConflict || errorMessage(t, response) != push.ErrTooManySubscription.Error() {
		t.Fatalf("response = %d %s, want 409", response.Code, response.Body)
	}
}

func TestSubscribeAnswers503WhenPushIsNotConfigured(t *testing.T) {
	api := newPushAPIFor(service.New(nil, nil), nil, nil)

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, push.SubscriptionsRoute, browserSubscriptionJSON},
		{http.MethodDelete, push.SubscriptionsRoute, `{"endpoint":"https://fcm.googleapis.com/fcm/send/abc123"}`},
		{http.MethodPost, push.TestRoute, ""},
	} {
		response := api.send(tc.method, tc.path, tc.body)
		if response.Code != http.StatusServiceUnavailable || errorMessage(t, response) != "push notifications are not configured" {
			t.Fatalf("%s %s = %d %s, want 503", tc.method, tc.path, response.Code, response.Body)
		}
	}
}

func TestUnsubscribeRemovesTheDevice(t *testing.T) {
	api := newPushAPI()
	api.send(http.MethodPost, push.SubscriptionsRoute, browserSubscriptionJSON)

	response := api.send(
		http.MethodDelete,
		push.SubscriptionsRoute,
		`{"endpoint":"https://fcm.googleapis.com/fcm/send/abc123"}`,
	)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
	stored, _ := api.repo.List(context.Background(), signedIn)
	if len(stored) != 0 {
		t.Fatalf("stored = %+v", stored)
	}
}

// An empty body is not malformed JSON: it names no endpoint, which the
// service rejects with its own message.
func TestUnsubscribeWithAnEmptyBodyNamesTheMissingEndpoint(t *testing.T) {
	api := newPushAPI()

	response := api.send(http.MethodDelete, push.SubscriptionsRoute, "")

	if response.Code != http.StatusBadRequest || errorMessage(t, response) != push.ErrInvalidEndpoint.Error() {
		t.Fatalf("response = %d %s, want 400 invalid endpoint", response.Code, response.Body)
	}
}

func TestSubscriptionStatusChecksThisAccountsExactEndpoint(t *testing.T) {
	api := newPushAPI()
	api.send(http.MethodPost, push.SubscriptionsRoute, browserSubscriptionJSON)

	response := api.send(
		http.MethodPost,
		push.SubscriptionStatusRoute,
		`{"endpoint":"https://fcm.googleapis.com/fcm/send/abc123"}`,
	)
	if response.Code != http.StatusOK || response.Body.String() != "{\"owned\":true}\n" {
		t.Fatalf("response = %d %s; the endpoint registered to this account was not recognized", response.Code, response.Body)
	}

	response = api.send(
		http.MethodPost,
		push.SubscriptionStatusRoute,
		`{"endpoint":"https://push.example.com/someone-elses-device"}`,
	)
	if response.Code != http.StatusOK || response.Body.String() != "{\"owned\":false}\n" {
		t.Fatalf("response = %d %s; an endpoint not registered to this account was reported as owned", response.Code, response.Body)
	}

	response = api.send(http.MethodPost, push.SubscriptionStatusRoute, `not json`)
	if response.Code != http.StatusBadRequest || errorMessage(t, response) != "invalid json" {
		t.Fatalf("response = %d %s, want 400 invalid json", response.Code, response.Body)
	}
	response = api.send(http.MethodPost, push.SubscriptionStatusRoute, `{}`)
	if response.Code != http.StatusBadRequest || errorMessage(t, response) != push.ErrInvalidEndpoint.Error() {
		t.Fatalf("response = %d %s, want 400 invalid endpoint", response.Code, response.Body)
	}
}

func TestTestNotificationGoesOnlyToTheCaller(t *testing.T) {
	api := newPushAPI()
	api.send(http.MethodPost, push.SubscriptionsRoute, browserSubscriptionJSON)
	_ = api.repo.Save(context.Background(), "other@example.com", validSubscription("https://push.example.com/other"))

	response := api.send(http.MethodPost, push.TestRoute, "")

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
	payloads := api.sender.sentPayloads()
	if len(payloads) != 1 {
		t.Fatalf("sent %d notifications, want 1", len(payloads))
	}
	var payload service.Notification
	if err := json.Unmarshal(payloads[0], &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Kind != push.KindTest || payload.Title == "" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestPushRoutesRejectTheWrongMethod(t *testing.T) {
	api := newPushAPI()

	for _, tc := range []struct{ path, method string }{
		{push.ConfigRoute, http.MethodPost},
		{push.SubscriptionsRoute, http.MethodGet},
		{push.SubscriptionStatusRoute, http.MethodGet},
		{push.TestRoute, http.MethodGet},
		{push.PresenceRoute, http.MethodGet},
	} {
		response := api.send(tc.method, tc.path, "")
		if response.Code != http.StatusMethodNotAllowed || errorMessage(t, response) != "method not allowed" {
			t.Fatalf("%s %s: status = %d, want 405", tc.method, tc.path, response.Code)
		}
	}
}

// Only a request the auth middleware signed in reaches the service; there is
// no fallback identity.
func TestPushRoutesRequireASignedInCaller(t *testing.T) {
	api := newPushAPI()

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, push.ConfigRoute, ""},
		{http.MethodPost, push.SubscriptionsRoute, browserSubscriptionJSON},
		{http.MethodDelete, push.SubscriptionsRoute, `{"endpoint":"https://fcm.googleapis.com/fcm/send/abc123"}`},
		{http.MethodPost, push.SubscriptionStatusRoute, `{"endpoint":"https://fcm.googleapis.com/fcm/send/abc123"}`},
		{http.MethodPost, push.TestRoute, ""},
		{http.MethodPost, push.PresenceRoute, `{"chatId":"beefcafe","clientId":"tab-1","revision":1}`},
	} {
		response := api.sendAs(nil, tc.method, tc.path, tc.body, "")
		if response.Code != http.StatusUnauthorized || errorMessage(t, response) != "authentication required" {
			t.Fatalf("%s %s without a caller = %d %s, want 401", tc.method, tc.path, response.Code, response.Body)
		}
	}
	if stored, _ := api.repo.List(context.Background(), signedIn); len(stored) != 0 {
		t.Fatalf("an anonymous request stored %+v", stored)
	}
	if len(api.sender.endpoints()) != 0 {
		t.Fatal("an anonymous request sent a notification")
	}
}

func TestPresenceRecordsAndWithdrawsAClaim(t *testing.T) {
	api := newPushAPI()

	if code := api.send(http.MethodPost, push.PresenceRoute, `{"chatId":"beefcafe","clientId":"tab-1","revision":1}`).Code; code != http.StatusNoContent {
		t.Fatalf("status = %d", code)
	}
	if !api.presence.IsWatching(signedIn, "beefcafe") {
		t.Fatal("posting a chat id should mark the caller as watching it")
	}

	if code := api.send(http.MethodPost, push.PresenceRoute, `{"chatId":"","clientId":"tab-1","revision":2}`).Code; code != http.StatusNoContent {
		t.Fatalf("status = %d", code)
	}
	if api.presence.IsWatching(signedIn, "beefcafe") {
		t.Fatal("an empty chat id should withdraw the claim")
	}
}

func TestPresenceRejectsANonPost(t *testing.T) {
	api := newPushAPI()

	response := api.send(http.MethodGet, push.PresenceRoute, "")

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", response.Code)
	}
}

// Whitespace is not a chat id: a client sending it is signing off, and must
// not be left holding a claim that silences its owner until the TTL runs out.
func TestPresenceTreatsABlankChatIDAsSigningOff(t *testing.T) {
	api := newPushAPI()

	api.send(http.MethodPost, push.PresenceRoute, `{"chatId":"beefcafe","clientId":"tab-1","revision":1}`)
	api.send(http.MethodPost, push.PresenceRoute, `{"chatId":"   ","clientId":"tab-1","revision":2}`)

	if api.presence.IsWatching(signedIn, "beefcafe") {
		t.Fatal("a whitespace chat id should withdraw the claim, not be ignored")
	}
}

func TestPresenceRejectsARequestWithoutAnOrderingRevision(t *testing.T) {
	api := newPushAPI()

	response := api.send(http.MethodPost, push.PresenceRoute, `{"chatId":"beefcafe","clientId":"tab-1"}`)

	if response.Code != http.StatusBadRequest || errorMessage(t, response) != "presence revision is required" {
		t.Fatalf("response = %d %s, want 400 presence revision is required", response.Code, response.Body)
	}
	if api.presence.IsWatching(signedIn, "beefcafe") {
		t.Fatal("a report without a revision was recorded")
	}

	response = api.send(http.MethodPost, push.PresenceRoute, `{"chatId":`)
	if response.Code != http.StatusBadRequest || errorMessage(t, response) != "invalid json" {
		t.Fatalf("response = %d %s, want 400 invalid json", response.Code, response.Body)
	}
}

func TestUnsubscribeRejectsMalformedJSON(t *testing.T) {
	api := newPushAPI()

	response := api.send(http.MethodDelete, push.SubscriptionsRoute, `{"endpoint":`)

	if response.Code != http.StatusBadRequest || errorMessage(t, response) != "invalid json" {
		t.Fatalf("response = %d %s, want 400 invalid json", response.Code, response.Body)
	}
}

// A caller whose email is only whitespace has no identity to key devices by,
// and is answered as if signed out.
func TestACallerWithoutAUsableEmailIsTreatedAsSignedOut(t *testing.T) {
	api := newPushAPI()

	response := api.sendAs(&coreaccess.Caller{Email: "   "}, http.MethodPost, push.SubscriptionsRoute, browserSubscriptionJSON, "")

	if response.Code != http.StatusUnauthorized || errorMessage(t, response) != "authentication required" {
		t.Fatalf("response = %d %s, want 401", response.Code, response.Body)
	}
}

func TestSubscribeReportsAStoreFailure(t *testing.T) {
	api := newPushAPI()
	api.repo.err = fmt.Errorf("disk on fire")

	response := api.send(http.MethodPost, push.SubscriptionsRoute, browserSubscriptionJSON)

	if response.Code != http.StatusInternalServerError || errorMessage(t, response) != "disk on fire" {
		t.Fatalf("response = %d %s, want 500 with the error", response.Code, response.Body)
	}
}
