import { applicationsService } from "@/modules/applications/services/applicationsService.ts";
import { useMarketplace } from "@/modules/applications/hooks/useMarketplace.ts";
import { useReleaseActions } from "./useMarketplaceActions.ts";

/**
 * Release updates for the installed apps. `onApplied` runs after each release
 * is applied, so a platform can refresh the extensions it has loaded.
 */
export function useAppUpdates(onApplied?: () => Promise<void> | void) {
  const marketplace = useMarketplace();
  return useReleaseActions(marketplace, async (id, version) => {
    const result = await applicationsService.applyRelease(id, version);
    await onApplied?.();
    return result;
  });
}
