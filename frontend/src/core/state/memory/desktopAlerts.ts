import { desktopService } from "@/core/services/desktopService.ts";
import { desktopAlertPreference } from "@/core/state/persistent/desktopAlertPreference.ts";

/** Shows an alert the server sent to this desktop app, unless turned off. */
export function showDesktopAlert(alert: {
  title: string;
  body?: string;
}): void {
  if (!desktopAlertPreference.enabled()) return;
  void desktopService.notify(alert.title, alert.body ?? "").catch(() => {});
}
