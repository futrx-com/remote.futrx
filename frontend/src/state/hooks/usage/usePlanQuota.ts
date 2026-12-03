import { useEffect, useState } from "preact/hooks";
import { agentQuotaApi } from "@/api/agents/agentQuotaApi.ts";
import type { AccountQuota } from "@/models/agentQuota.ts";
import type { PlanQuotaProvider } from "@/models/planQuota.ts";
import { useAuthContext } from "@/state/context/AuthContext.tsx";
import { projectPlanQuota } from "@/state/hooks/usage/planQuotaState.ts";
import { startPlanQuotaUpdates } from "@/state/hooks/usage/planQuotaUpdates.ts";

export interface PlanQuotaState {
  providers: PlanQuotaProvider[];
  loading: boolean;
}

/** Reads each account's plan limits while the Usage tab is mounted, ages each
 *  reading, and attributes it to a saved account from the agent-auth catalog.
 *  The server asks the providers for current limits as these requests come. */
export function usePlanQuota(): PlanQuotaState {
  const { agentAuth } = useAuthContext();
  const [quotas, setQuotas] = useState<AccountQuota[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [nowMs, setNowMs] = useState(Date.now);

  useEffect(() => startPlanQuotaUpdates({
    load: (signal) => agentQuotaApi.list(signal),
    onSnapshot: setQuotas,
    onSettled: () => setLoading(false),
    onClock: setNowMs,
  }), []);

  return {
    providers: projectPlanQuota(quotas ?? [], agentAuth.providers, { nowMs }),
    loading,
  };
}
