import { send } from "#core/transport/request.ts";

export const REMINDERS = "/api/reminders";

export interface Reminder {
  id: string;
  name: string;
  hint: string;
  enabled: boolean;
  times: string[];
  notifiedAt: string | null;
}

export const saveReminder = (id: string, enabled: boolean, times: string[]) => send<Reminder[]>("PUT", `${REMINDERS}/${id}`, { enabled, times });
