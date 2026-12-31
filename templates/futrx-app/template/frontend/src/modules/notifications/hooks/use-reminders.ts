import { useAction } from "#core/hooks/use-action.ts";
import { useData } from "#core/hooks/use-data.ts";
import { patch, refresh } from "#core/state/data.ts";
import { type Reminder, REMINDERS, saveReminder } from "#modules/notifications/transport/reminders.ts";

export function useReminders() {
  const reminders = useData<Reminder[]>(REMINDERS);
  const { error, run } = useAction();

  const change = (id: string, enabled: boolean, times: string[]) =>
    run(async () => {
      patch<Reminder[]>(REMINDERS, (list) => list.map((item) => (item.id === id ? { ...item, enabled, times } : item)));
      try {
        await saveReminder(id, enabled, times);
      } finally {
        await refresh(REMINDERS);
      }
    });

  return { reminders, error, change };
}
