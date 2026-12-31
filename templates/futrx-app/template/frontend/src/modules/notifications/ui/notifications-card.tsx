import { Button } from "#core/ui/button.tsx";
import { Card } from "#core/ui/card.tsx";
import { Switch } from "#core/ui/field.tsx";
import { icons } from "#core/ui/icons.ts";
import { ErrorNote } from "#core/ui/states.tsx";
import { usePush } from "#modules/notifications/hooks/use-push.ts";
import { useReminders } from "#modules/notifications/hooks/use-reminders.ts";
import { ReminderRow } from "#modules/notifications/ui/reminder-row.tsx";

const WHY = {
  on: "This device gets them.",
  off: "Get reminders on this device, also when the app is closed.",
  blocked: "They are blocked for this app. Allow them in your device's settings, then come back.",
  framed: "Open the app in its own window to turn them on.",
  install: "On iPhone and iPad, install the app on your home screen first.",
  unsupported: "This browser can't show them."
};

export function NotificationsCard() {
  const push = usePush();
  const { reminders, error, change } = useReminders();
  return (
    <Card title="Notifications" icon={icons.Bell}>
      <Switch
        label="On this device"
        text={push.state ? WHY[push.state] : "Checking"}
        on={push.state === "on"}
        disabled={push.busy || !["on", "off"].includes(push.state ?? "")}
        onChange={(on) => (on ? push.turnOn() : push.turnOff())}
      />
      <ErrorNote>{push.error || error}</ErrorNote>
      {push.state === "on" ? (
        <Button icon={icons.Bell} busy={push.busy} onClick={push.test}>
          Send a test
        </Button>
      ) : null}
      {(reminders.value ?? []).map((reminder) => (
        <ReminderRow key={reminder.id} reminder={reminder} onChange={(enabled, times) => change(reminder.id, enabled, times)} />
      ))}
    </Card>
  );
}
