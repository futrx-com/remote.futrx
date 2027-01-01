import { useEffect } from "react";
import { useStore } from "zustand";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { LIMIT_RESET_TICK_MS } from "@/modules/usage/constants/limitResets.ts";
import { limitResetService } from "@/modules/usage/services/limitResetService.ts";
import { limitResetStore } from "@/modules/usage/state/limitResetStore.ts";

/** The resets an administrator has not dismissed yet, checked about hourly
 *  while the app is open. Everyone else gets none and asks for none. */
export function useLimitResetNotice() {
  const { auth, agentAuth } = useAuthContext();
  const { accounts, dismissed, load, dismiss } = useStore(limitResetStore);
  const enabled = auth.authenticated && auth.isAdmin;

  useEffect(() => {
    if (!enabled) return;
    void load();
    const timer = setInterval(() => void load(), LIMIT_RESET_TICK_MS);
    return () => clearInterval(timer);
  }, [enabled, load]);

  const { items, keys } = limitResetService.notice(
    enabled ? accounts : [],
    agentAuth.providers,
    dismissed,
  );
  return { items, dismiss: () => dismiss(keys) };
}
