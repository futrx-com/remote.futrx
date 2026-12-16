import { useEffect, useState } from "preact/hooks";
import { agentQuotaService } from "@/modules/usage/services/web/agentQuotaService.web.ts";
import type { AccountQuota } from "@/modules/usage/models/web/agentQuota.web.ts";
import type { PlanQuotaProvider } from "@/modules/usage/models/web/planQuota.web.ts";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { projectPlanQuota } from "@/modules/usage/services/web/planQuotaState.web.ts";
import { startPlanQuotaUpdates } from "@/modules/usage/state/memory/web/planQuotaUpdates.web.ts";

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

  useEffect(
    () =>
      startPlanQuotaUpdates({
        load: (signal) => agentQuotaService.list(signal),
        onSnapshot: setQuotas,
        onSettled: () => setLoading(false),
        onClock: setNowMs,
      }),
    [],
  );

  return {
    providers: projectPlanQuota(quotas ?? [], agentAuth.providers, { nowMs }),
    loading,
  };
}
