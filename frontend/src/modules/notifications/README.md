# notifications

Web Push notifications: asking for permission, keeping this browser subscribed, and clearing notifications for a chat you are already watching.

## State

[`pushNotificationStore.ts`](state/memory/pushNotificationStore.ts) tracks the current browser subscription state. [`pushDeviceOptInService.ts`](state/persistent/pushDeviceOptInService.ts) remembers device opt-in. [`pushPresenceStore.ts`](state/memory/pushPresenceStore.ts) tracks what is being watched so the workspace can reconcile notifications.

## Interfaces

[`usePushNotifications`](hooks/usePushNotifications.ts) exposes subscription controls and [`useWorkspacePushLifecycle`](hooks/useWorkspacePushLifecycle.ts) connects them to workspace navigation. The [subscription adapter](transport/pushSubscriptionApi.ts) coordinates browser PushManager and server requests.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
