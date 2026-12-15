# Components and state

Trace a missing notification through three places. The browser holds the
subscription and permission, the server stores the registration, and the
service worker displays the alert. Check which of these still exists after
a restart before clearing any data.

```mermaid
flowchart LR
    UI["Settings UI"] --> API["Push API"]
    Events["Chat events"] --> Service["Push service"]
    API --> Service
    Service --> Store["Subscription store"]
    Service --> WebPush["Web Push client"]
    WebPush --> Browser["Browser service worker"]
```

## Responsibilities

| Part | Responsibility |
| --- | --- |
| Settings UI | Shows support, permission, subscription, test, and error states |
| Push API | Authenticates the user and accepts subscriptions and presence updates |
| Push service | Chooses recipients and sends notifications to their devices |
| Subscription store | Persists the VAPID key and per-user browser subscriptions |
| Web Push client | Encrypts payloads and safely connects to push providers |
| Service worker | Displays notifications and routes clicks into the application |

## State locations

| State | Location | Lifetime |
| --- | --- | --- |
| VAPID key pair | `DATA_DIR/webpush-vapid.json` | Until deliberately rotated |
| Browser subscriptions | `DATA_DIR/push-subscriptions/` | Until disabled, retired, logout, or user removal |
| Presence claims | Backend memory | Claims live for 55 seconds; revisions are bounded per user |
| Parked-question state | Backend memory | Until a user, completion, or error event |
| Browser permission and subscription | Browser profile | Controlled by the browser and user |
| Per-account opt-in for this browser | `localStorage`, `remote.futrx.pushOptIn` (SHA-256 fingerprints, not addresses) | Until the account turns notifications off or signs out |

At startup, Remote loads or creates the VAPID key, verifies the key pair, and
constructs the Web Push client. If that fails, notifications are disabled but
the rest of Remote still starts normally.

## Main source locations

- [`backend/internal/modules/push/`](../../../backend/internal/modules/push/README.md): registrations, delivery, presence, chat alerts, the push API, and their storage
- [`backend/internal/modules/push/service/chat_alert.go`](../../../backend/internal/modules/push/service/chat_alert.go): which chat events notify, and unread limiting
- [`backend/cmd/remote/notifying_repositories.go`](../../../backend/cmd/remote/notifying_repositories.go): hands every stored chat event to push
- [`backend/internal/modules/push/integration/webpush/`](../../../backend/internal/modules/push/integration/webpush/)
- [`frontend/src/modules/notifications/transport/pushSubscriptionApi.ts`](../../../frontend/src/modules/notifications/transport/pushSubscriptionApi.ts)
- [`frontend/src/modules/notifications/transport/pushDeviceRegistration.ts`](../../../frontend/src/modules/notifications/transport/pushDeviceRegistration.ts)
- [`frontend/src/modules/notifications/transport/pushSubscriptionOwnership.ts`](../../../frontend/src/modules/notifications/transport/pushSubscriptionOwnership.ts)
- [`frontend/src/modules/notifications/state/persistent/pushDeviceOptInService.ts`](../../../frontend/src/modules/notifications/state/persistent/pushDeviceOptInService.ts)
- [`frontend/src/modules/notifications/state/memory/pushPresenceStore.ts`](../../../frontend/src/modules/notifications/state/memory/pushPresenceStore.ts)
- [`frontend/public/sw.js`](../../../frontend/public/sw.js)
