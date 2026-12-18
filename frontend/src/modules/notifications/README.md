# notifications

Web Push notifications: asking for permission, keeping this browser subscribed, and clearing notifications for a chat you are already watching.

## State

[`pushNotificationStore.ts`](state/pushNotificationStore.web.ts) tracks the current browser subscription state. [`pushDeviceOptInService.ts`](state/pushDeviceOptInService.web.ts) remembers device opt-in. [`pushPresenceStore.ts`](state/pushPresenceStore.web.ts) tracks what is being watched so the workspace can reconcile notifications.

## Interfaces

[`usePushNotifications`](hooks/usePushNotifications.web.ts) exposes subscription controls and [`useWorkspacePushLifecycle`](hooks/useWorkspacePushLifecycle.web.ts) connects them to workspace navigation. The [subscription adapter](transport/pushSubscriptionApi.web.ts) coordinates browser PushManager and server requests.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.

## React Native notifications

The native app registers an Expo Push token over the signed-in Remote API.
The server sends native alerts through Expo to APNs and FCM. Message text and
project names stay in Remote. Notification taps open the chat in the signed-in
workspace. Turning notifications off or signing out unregisters the current
device.

Build a development or release app with the Expo project ID in
`EXPO_PUBLIC_EAS_PROJECT_ID`, APNs credentials for iOS, and Firebase Cloud
Messaging credentials for Android. Pass the Android app configuration file
through `REMOTE_ANDROID_GOOGLE_SERVICES_FILE` when generating the native app.
The notification config plugin adds the platform integration during the build.

On an installed build connected to an updated Remote server, open Settings →
Notifications, turn alerts on, and send a test. Repeat with the app backgrounded,
then open a chat notification and check that it selects the correct chat.
