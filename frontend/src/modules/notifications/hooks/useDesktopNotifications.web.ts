import { useState } from "react";
import { desktopService } from "@/core/services/desktopService.ts";
import { desktopAlertPreference } from "@/core/state/persistent/desktopAlertPreference.ts";
import { messageOf } from "@/core/errors/messageOf.ts";

/**
 * The notification settings of the desktop app, in the shape of the web push
 * ones. The server sends alerts down the workspace socket, so turning them on
 * or off only changes what this app shows.
 */
export function useDesktopNotifications() {
  const [enabled, setEnabled] = useState(desktopAlertPreference.enabled);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  function change(next: boolean) {
    desktopAlertPreference.setEnabled(next);
    setEnabled(next);
    setError(null);
    setNotice(next ? "This device will now receive notifications." : null);
  }

  return {
    status: enabled ? ("on" as const) : ("off" as const),
    blocker: null,
    busy: false,
    testing: false,
    error,
    notice,
    enable: async () => change(true),
    disable: async () => change(false),
    sendTest: async () => {
      setError(null);
      setNotice(null);
      try {
        await desktopService.notify("remote.futrx", "Notifications work.");
        setNotice("Test sent. It should arrive in a few seconds.");
      } catch (cause) {
        setError(messageOf(cause, String(cause)));
      }
    },
  };
}
