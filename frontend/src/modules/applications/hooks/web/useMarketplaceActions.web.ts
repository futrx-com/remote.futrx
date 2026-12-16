import { useEffect, useState } from "preact/hooks";
import { useMarketplace } from "@/modules/applications/hooks/web/useMarketplace.web.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/web/useApplications.web.ts";
import type { MarketplaceListing } from "@/modules/applications/models/application.ts";

export function useMarketplaceActions(controller: ApplicationsController) {
  const context = useMarketplace();
  const marketplace =
    controller.scope === "global" && controller.managesPackages
      ? context
      : null;
  const refresh = marketplace?.refresh;
  const [busy, setBusy] = useState("");
  const [feedback, setFeedback] = useState("");
  useEffect(() => {
    void refresh?.();
  }, [refresh, controller.instances, controller.packages]);

  const apply = async (app: MarketplaceListing) => {
    setBusy(app.id);
    setFeedback("");
    try {
      const result = await controller.applyRelease(app.id, app.version);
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
  return { marketplace, refresh, feedback, busy, apply };
}
