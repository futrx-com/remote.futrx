# Notifications

Sends notifications to the phones and computers that turned them on in Settings.

- **Owns:** `.data/push.json` with this app's push keys and the devices' addresses. They stay out of the database, because a chat agent may read that.
- **Used by:** `core/schedule`. Other modules never call this one. They register with the schedule and return a message, or call `app.Schedule.Notify`.
- **Addresses:** `/api/notifications` (key), `…/subscribe`, `…/unsubscribe`, `…/known`, `…/test`.
