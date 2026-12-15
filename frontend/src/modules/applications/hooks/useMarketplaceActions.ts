import { applicationsService } from "@/modules/applications/services/applicationsService.ts";
import { useSyncExtensions } from "@/modules/applications/hooks/useExtensions.ts";
import { useEffect, useState } from "preact/hooks";
import { useMarketplace } from "@/modules/applications/hooks/useMarketplace.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import type { MarketplaceListing } from "@/modules/applications/models/application.ts";

export function useMarketplaceActions(controller: ApplicationsController) {
  const context = useMarketplace();
  const marketplace =
    controller.scope === "global" && controller.managesPackages
      ? context
      : null;
  const refresh = marketplace?.refresh;
  useEffect(() => {
    void refresh?.();
  }, [refresh, controller.instances, controller.packages]);

  return useReleaseActions(marketplace, controller.applyRelease);
}

export function useAppUpdates() {
  const marketplace = useMarketplace();
  const syncExtensions = useSyncExtensions();
  return useReleaseActions(marketplace, async (id, version) => {
    const result = await applicationsService.applyRelease(id, version);
    await syncExtensions();
    return result;
  });
}

function useReleaseActions(
  marketplace: ReturnType<typeof useMarketplace>,
  applyRelease: ApplicationsController["applyRelease"],
) {
  const [busy, setBusy] = useState("");
  const [feedback, setFeedback] = useState("");
  const apply = async (app: MarketplaceListing) => {
    setBusy(app.id);
    setFeedback("");
    try {
      const result = await applyRelease(app.id, app.version);
      const failures = result.upgraded?.filter((item) => item.error) ?? [];
      if (failures.length) {
        setFeedback(
          failures.map((item) => item.name + ": " + item.error).join("\n"),
        );
      } else {
        setFeedback(
          app.available
            ? app.name + " is ready to install."
            : app.name + " updated to " + app.version + ".",
        );
      }
    } catch (cause) {
      setFeedback((cause as Error).message);
    } finally {
      await marketplace?.refresh();
      setBusy("");
    }
  };
  return { marketplace, refresh: marketplace?.refresh, feedback, busy, apply };
}
