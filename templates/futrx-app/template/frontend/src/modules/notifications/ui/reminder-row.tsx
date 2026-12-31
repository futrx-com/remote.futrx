import { useEffect, useState } from "react";

import { IconButton } from "#core/ui/button.tsx";
import { Switch } from "#core/ui/field.tsx";
import { icons } from "#core/ui/icons.ts";
import { nextTime } from "#modules/notifications/services/times.ts";
import type { Reminder } from "#modules/notifications/transport/reminders.ts";

const MOST = 12;

export function ReminderRow({ reminder, onChange }: { reminder: Reminder; onChange: (enabled: boolean, times: string[]) => void }) {
  const [times, setTimes] = useState(reminder.times);
  const saved = reminder.times.join();
  useEffect(() => setTimes(saved ? saved.split(",") : []), [saved]);

  // A time is saved when the user is done with it, not with every number they turn.
  const save = (next: string[]) => {
    setTimes(next);
    if (next.every(Boolean) && next.join() !== saved) {
      onChange(reminder.enabled, next);
    }
  };

  return (
    <>
      <Switch label={reminder.name} text={reminder.hint} on={reminder.enabled} onChange={(on) => onChange(on, reminder.times)} />
      {reminder.enabled && times.length ? (
        <div className="times">
          {times.map((time, at) => (
            <span className="time" key={at}>
              <input
                type="time"
                aria-label={`${reminder.name}, time ${at + 1}`}
                value={time}
                onChange={(event) => setTimes(times.with(at, event.currentTarget.value))}
                onBlur={() => save(times)}
              />
              {times.length > 1 ? <IconButton icon={icons.X} label={`Remove ${time}`} onClick={() => save(times.toSpliced(at, 1))} /> : null}
            </span>
          ))}
          {times.length < MOST ? <IconButton icon={icons.Plus} label={`Add a time for ${reminder.name}`} onClick={() => save([...times, nextTime(times)])} /> : null}
        </div>
      ) : null}
    </>
  );
}
