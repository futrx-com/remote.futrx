import { useEffect } from "react";
import { appLifecycleService } from "@/core/services/appLifecycleService";
import { SELF_UPDATE_CHECK_INTERVAL_MS } from "@/modules/server/constants/server.ts";
import { selfUpdateService } from "@/modules/server/services/selfUpdateService.ts";

/** Hidden tabs defer discovery until they become visible or reconnect. */
export function usePeriodicUpdateCheck(
  enabled: boolean,
  lastAttempt: { current: number | null },
  check: () => void,
) {
  useEffect(() => {
    if (!enabled) return;
    const checkIfDue = () => {
      if (
        appLifecycleService.isVisible() &&
        selfUpdateService.checkDue(lastAttempt.current, Date.now())
      )
        check();
    };
    const interval = setInterval(() => {
      if (appLifecycleService.isVisible()) check();
    }, SELF_UPDATE_CHECK_INTERVAL_MS);
    const unsubscribe = appLifecycleService.subscribe(checkIfDue);
    return () => {
      clearInterval(interval);
      unsubscribe();
    };
  }, [enabled, lastAttempt, check]);
}
