# Push notifications developer guide

Follow a notification from the moment an agent needs help to the moment
a teammate opens the right chat on their phone. Test registration on each
browser you want to notify, including installed web apps.

If **Send a test** works but an agent alert never appears, check
[event eligibility](03-event-to-delivery-pipeline.md) and
[active viewers](04-presence-display-and-click-routing.md) before
registering the device again.

## Complete flow

```mermaid
flowchart LR
    Browser["Browser subscribes"] --> Remote["Remote stores device"]
    Event["Agent event"] --> Remote
    Remote --> Relay["Push provider"]
    Relay --> Worker["Service worker"]
    Worker --> Alert["Notification"]
    Alert --> Chat["Open chat"]
```

The subscription belongs to a signed-in user and a browser. For each
eligible event, Remote selects recipients and sends an encrypted
notification to their registered devices through a push provider.

## Documents

| Document | Explains |
| --- | --- |
| [Components and state](01-components-and-state.md) | The main pieces and where state lives |
| [Device subscription lifecycle](02-device-subscription-lifecycle.md) | Turning notifications on and off |
| [Event-to-delivery pipeline](03-event-to-delivery-pipeline.md) | Turning an agent event into Web Push |
| [Presence, display, and click routing](04-presence-display-and-click-routing.md) | Avoiding redundant alerts and opening chats |
| [Security and failure model](05-security-and-failure-model.md) | Outbound-request protection and known gaps |

## Notification types

| Event | Notification |
| --- | --- |
| Agent calls `AskUserQuestion` | The agent needs an answer |
| Interactive turn completes | Turn finished |
| Interactive run fails | Run failed |
| Application-started turn completes or fails | Application result, including work started by Scheduled Tasks |
| Legacy scheduled run completes or fails | Legacy scheduled task result |
| User selects **Send a test** | Test notification |
