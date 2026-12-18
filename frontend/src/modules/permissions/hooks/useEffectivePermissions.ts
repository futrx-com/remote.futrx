import { useEffect, useState } from "react";
import type { EffectivePermissionSnapshot } from "@/modules/permissions/models/rbac.ts";
import { usePermissionLookup } from "@/modules/permissions/hooks/usePermissionLookup.ts";
import { EFFECTIVE_PERMISSIONS_REFRESH_MS } from "@/modules/permissions/constants/rbac.ts";
import { appLifecycleService } from "@/core/services/appLifecycleService";
import { permissionChanges } from "@/modules/permissions/state/permissionChanges.ts";

// UI decisions are hints only: owning services re-check every operation.
// Hide actions while loading or after a failed refresh. Ignore stale responses.
export function useEffectivePermissions(projectId?: string) {
  const lookup = usePermissionLookup();
  const [snapshot, setSnapshot] = useState<EffectivePermissionSnapshot>({
    values: {},
  });
  useEffect(() => {
    let disposed = false;
    let sequence = 0;
    const refresh = async () => {
      const current = ++sequence;
      const next = await lookup.effectiveSnapshot(projectId);
      if (!disposed && current === sequence) setSnapshot(next);
    };
    void refresh();
    const unsubscribeForeground = appLifecycleService.subscribe(refresh);
    const unsubscribeChanges = permissionChanges.subscribe(refresh);
    const timer = setInterval(refresh, EFFECTIVE_PERMISSIONS_REFRESH_MS);
    return () => {
      disposed = true;
      clearInterval(timer);
      unsubscribeForeground();
      unsubscribeChanges();
    };
  }, [projectId, lookup]);
  return snapshot.scope === projectId ? snapshot.values : {};
}
