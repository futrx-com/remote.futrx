import { useEffect } from "react";
import { ADMIN_SETUP_POLL_INTERVAL_MS } from "@/modules/auth/constants/auth.ts";

export function useAdminSetupPolling(
  refresh: () => Promise<void>,
  enabled: boolean,
) {
  useEffect(() => {
    if (!enabled) return;

    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const poll = async () => {
      try {
        await refresh();
      } catch {
        // A transient request failure should not stop setup discovery.
      } finally {
        if (!cancelled) timer = setTimeout(poll, ADMIN_SETUP_POLL_INTERVAL_MS);
      }
    };

    timer = setTimeout(poll, ADMIN_SETUP_POLL_INTERVAL_MS);
    return () => {
      cancelled = true;
      if (timer !== undefined) clearTimeout(timer);
    };
  }, [enabled, refresh]);
}
