import { applicationsService } from "@/modules/applications/services/applicationsService.ts";
import { useSyncExtensions } from "@/modules/applications/hooks/useExtensions.web.ts";
import { useMarketplace } from "@/modules/applications/hooks/useMarketplace.ts";
import { useReleaseActions } from "./useMarketplaceActions.ts";

export function useAppUpdates() {
  const marketplace = useMarketplace();
  const syncExtensions = useSyncExtensions();
  return useReleaseActions(marketplace, async (id, version) => {
    const result = await applicationsService.applyRelease(id, version);
    await syncExtensions();
    return result;
  });
}
