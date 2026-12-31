// Choices live in the database, so they are the same on every device and never have to be made twice.
import { current, patch, refresh } from "#core/state/data.ts";
import { toast } from "#core/state/messages.ts";
import { send } from "#core/transport/request.ts";

export const SETTINGS = "/api/settings";
export type Settings = Record<string, unknown>;

export async function saveSetting(name: string, value: unknown): Promise<void> {
  const before = (current(SETTINGS).value as Settings | undefined)?.[name];
  patch<Settings>(SETTINGS, (all) => ({ ...all, [name]: value }));
  try {
    await send("PUT", `${SETTINGS}/${name}`, { value });
    await refresh(SETTINGS);
  } catch (error) {
    patch<Settings>(SETTINGS, (all) => ({ ...all, [name]: before }));
    toast((error as Error).message, { tone: "bad" });
  }
}

// Reminders come at the right time only if the server knows where the user is.
export async function saveTimeZone(settings: Settings) {
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (zone && settings.timeZone !== zone) {
    await saveSetting("timeZone", zone);
  }
}
