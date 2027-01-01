import { useEffect, useState } from "react";
import { useStore } from "zustand";
import { agentQuotaService } from "@/modules/usage/services/agentQuotaService.ts";
import type { AccountQuota } from "@/modules/usage/models/agentQuota.ts";
import type { PlanQuotaProvider } from "@/modules/usage/models/planQuota.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { projectPlanQuota } from "@/modules/usage/services/planQuotaState.ts";
import { limitResetStore } from "@/modules/usage/state/limitResetStore.ts";
import { startPlanQuotaUpdates } from "@/modules/usage/state/planQuotaUpdates.ts";

export interface PlanQuotaState {
  providers: PlanQuotaProvider[];
  loading: boolean;
}

/** Reads each account's plan limits while the Usage tab is mounted, ages each
 *  reading, and attributes it to a saved account from the agent-auth catalog.
 *  The server asks the providers for current limits as these requests come.
 *  Administrators also get the accounts' current limit resets. */
export function usePlanQuota(): PlanQuotaState {
  const { auth, agentAuth } = useAuthContext();
  const { accounts: resets, attempts, load } = useStore(limitResetStore);
  const [quotas, setQuotas] = useState<AccountQuota[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [nowMs, setNowMs] = useState(Date.now);

  useEffect(
    () =>
      startPlanQuotaUpdates({
        load: (signal) => agentQuotaService.list(signal),
        onSnapshot: setQuotas,
        onSettled: () => setLoading(false),
        onClock: setNowMs,
      }),
    // Using a reset changes the limits, so read them again at once.
    [attempts],
  );

  useEffect(() => {
    if (auth.isAdmin) void load({ fresh: true });
  }, [auth.isAdmin, load]);

  return {
    providers: projectPlanQuota(
      quotas ?? [],
      agentAuth.providers,
      { nowMs },
      auth.isAdmin ? resets : [],
    ),
    loading,
  };
}
