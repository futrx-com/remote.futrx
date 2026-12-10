# Push

## Owns

Browser notifications through Web Push, and the presence signal that keeps
them away from a user who is already looking. Its frontend pair is
`frontend/src/modules/notifications`; the end-to-end design is in the
[push notifications developer guide](../../../../docs/dev/push-notifications/README.md).

- Device registrations: each user's browser subscriptions, keyed by their
  lower-cased email. A subscription must have a public `https` endpoint (no
  localhost, private, or reserved address, no credentials or fragment), a
  P-256 public key, and a 16-byte auth secret. A user holds at most
  `MaxSubscriptionsPerUser` devices; registering a known endpoint again is a
  refresh, not a new device. Browser subscriptions are origin-wide, so the
  browser asks whether an endpoint belongs to the signed-in account before
  trusting it.
- Delivery: `Notify` fans a notification out to every device of every
  recipient, once per recipient however often they are listed. A device the
  push service reports as retired (404 or 410) is forgotten; any other failure
  keeps it. `NotifyAsync` delivers in the background within `DeliveryTimeout`,
  so the chat event path never waits on a push service. Urgent notifications
  (the agent waiting on an answer) go out at high urgency and expire after
  `UrgentDeliveryTTL`; the rest at normal urgency after `DeliveryTTL`.
- Presence: which chat each user's clients have on screen, so the notifier
  can skip a user who is already watching. Each client's reports are ordered
  by revision, so a delayed claim cannot undo a newer release. A claim lasts
  `PresenceTTL` unless renewed, an empty chat id releases it, and a user
  keeps at most `MaxPresenceClientsPerUser` clients.
- Who may do what: every signed-in user manages only their own devices and
  presence and sends the test notification only to themselves. The service
  takes the caller; the handler only reads who is calling from the auth
  middleware's record and maps errors to status codes.

Without a usable VAPID key, push is disabled rather than fatal: the config
reports `enabled: false`, registering and the test answer 503, and fan-out
does nothing. Removing a user's devices still works.

Who to notify about a chat event, and what the notification says, is not part
of the feature: `internal/service/push_notifier.go`,
`push_notification_text.go`, and `chat_notification_audience.go` join chat,
project, user, and push in the wiring.

## Storage

- `DATA_DIR/push-subscriptions/sha256-<hash of email>.json`: one file per
  user (folder mode 0700, file mode 0600), named by a hash so a listing does
  not reveal the accounts. It is removed with the user's last device.
- `DATA_DIR/webpush-vapid.json` (mode 0600): the VAPID key pair, minted on
  first start. Rotating it invalidates every browser subscription.

Files are replaced through a temporary copy. Presence is kept in memory only;
losing it costs at most one extra notification.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/push/config` | Whether push is enabled, the key to subscribe with, and whether the caller has a device |
| `POST` | `/api/push/subscriptions` | Register the body of `PushSubscription.toJSON()` for the caller |
| `DELETE` | `/api/push/subscriptions` | Remove the caller's device with the given endpoint |
| `POST` | `/api/push/subscriptions/status` | Whether the given endpoint belongs to the caller |
| `POST` | `/api/push/test` | Send a test notification to the caller's devices |
| `POST` | `/api/push/presence` | Claim (`chatId`) or release (empty `chatId`) the chat on screen, with `clientId` and `revision` |

Status codes: 401 without a session, 405 for another method, 400 for
malformed JSON, an invalid endpoint or keys, or a presence report without a
revision, 409 when the caller already has the maximum number of devices, and
503 when push is not configured.

## Integrations

`integration/webpush` implements the service's `Sender`. Payload encryption
and VAPID signing are done by `github.com/SherClockHolmes/webpush-go`; the
client owns endpoint safety and response handling. It refuses an endpoint
that is not `https` on a public address before sending anything, and maps a
retired subscription to `ErrGone`. `NewSafeHTTPClient` is the HTTP client the
wiring gives it: it resolves each host once, refuses the host if any answer
is not public, dials only the checked address, and never uses a proxy or
follows a redirect.

## Depends on

- `core/access` and `core/transport`: the signed-in caller, JSON decoding,
  and responses.
- `core/storage`: replacing files through a temporary copy.
- The wiring (`internal/service/services.go`) loads or mints the VAPID key
  through the store, builds the Web Push client with the server's base URL as
  the VAPID subject, and turns push off if any step fails. It hands the
  `Service` and `Presence` to the chat push notifier, and the `Service` to
  user-removal cleanup, which calls `UnsubscribeAll`.
