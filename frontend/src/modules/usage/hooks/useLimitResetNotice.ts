import { useEffect } from "react";
import { useStore } from "zustand";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { usePeriodicUpdateCheck } from "@/modules/server/hooks/usePeriodicUpdateCheck.ts";
import { limitResetService } from "@/modules/usage/services/limitResetService.ts";
import { limitResetStore } from "@/modules/usage/state/limitResetStore.ts";

/** The resets an administrator has not dismissed yet, checked every hour like
 *  updates. Everyone else gets none and asks for none. */
export function useLimitResetNotice() {
  const { auth, agentAuth } = useAuthContext();
  const { accounts, dismissed, lastCheck, load, dismiss } =
    useStore(limitResetStore);
  const enabled = auth.authenticated && auth.isAdmin;

  useEffect(() => {
    if (enabled && lastCheck.current === null) void load();
  }, [enabled, lastCheck, load]);
  usePeriodicUpdateCheck(enabled, lastCheck, load);

  const { items, keys } = limitResetService.notice(
    enabled ? accounts : [],
    agentAuth.providers,
    dismissed,
  );
  return { items, dismiss: () => dismiss(keys) };
}
