# notifications

Web Push notifications: asking for permission, keeping this browser subscribed, and clearing notifications for a chat you are already watching.

## State

[`pushNotificationStore.ts`](state/memory/web/pushNotificationStore.web.ts) tracks the current browser subscription state. [`pushDeviceOptInService.ts`](state/persistent/web/pushDeviceOptInService.web.ts) remembers device opt-in. [`pushPresenceStore.ts`](state/memory/web/pushPresenceStore.web.ts) tracks what is being watched so the workspace can reconcile notifications.

## Interfaces

[`usePushNotifications`](hooks/web/usePushNotifications.web.ts) exposes subscription controls and [`useWorkspacePushLifecycle`](hooks/web/useWorkspacePushLifecycle.web.ts) connects them to workspace navigation. The [subscription adapter](transport/web/pushSubscriptionApi.web.ts) coordinates browser PushManager and server requests.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
