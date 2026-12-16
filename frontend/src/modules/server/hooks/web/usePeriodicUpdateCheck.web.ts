import { useEffect } from "preact/hooks";
import { SELF_UPDATE_CHECK_INTERVAL_MS } from "@/modules/server/constants/web/server.web.ts";
import { selfUpdateService } from "@/modules/server/services/web/selfUpdateService.web.ts";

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
        document.visibilityState === "visible" &&
        selfUpdateService.checkDue(lastAttempt.current, Date.now())
      )
        check();
    };
    const interval = window.setInterval(() => {
      if (document.visibilityState === "visible") check();
    }, SELF_UPDATE_CHECK_INTERVAL_MS);
    document.addEventListener("visibilitychange", checkIfDue);
    window.addEventListener("online", checkIfDue);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", checkIfDue);
      window.removeEventListener("online", checkIfDue);
    };
  }, [enabled, lastAttempt, check]);
}
