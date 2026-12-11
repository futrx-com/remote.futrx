import { useEffect, useState } from "preact/hooks";
import { useMarketplace } from "@/modules/applications/hooks/useMarketplace.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import type { MarketplaceListing } from "@/modules/applications/models/application.ts";

export function MarketplaceApplications({
  controller,
}: {
  controller: ApplicationsController;
}) {
  const marketplace = useMarketplace();
  const refresh = marketplace?.refresh;
  const [busy, setBusy] = useState("");
  const [feedback, setFeedback] = useState("");
  useEffect(() => {
    void refresh?.();
  }, [refresh, controller.instances, controller.packages]);
  if (!marketplace) return null;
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
      await marketplace.refresh();
      setBusy("");
    }
  };
  return (
    <section class="space-y-2">
      <h3 class="text-[13px] font-medium text-ink-100">Marketplace releases</h3>
      {marketplace.error && (
        <p role="alert" class="text-accent-red text-xs">
          {marketplace.error} <button onClick={refresh}>Retry</button>
        </p>
      )}
      {marketplace.apps.map((app) => (
        <div
          key={app.id}
          class="rounded-md border border-line bg-surface px-3 py-2"
        >
          <div class="flex items-center gap-3">
            <div class="flex-1 min-w-0">
              <strong class="text-[13px] text-ink-100">{app.name}</strong>
              <span class="ml-2 text-xs text-ink-400">
                {app.update && app.localVersion !== app.version
                  ? app.localVersion + " → "
                  : ""}
                {app.version}
              </span>
              <p class="text-xs text-ink-400">{app.description}</p>
            </div>
            {app.update || app.available ? (
              <button
                type="button"
                disabled={!!busy}
                class="rounded-control bg-accent-blue/15 px-3 py-1 text-xs text-accent-blue disabled:opacity-50"
                title={
                  app.update
                    ? "Update the server catalog and running copies; stopped copies update on start"
                    : "Add this release to the server catalog"
                }
                onClick={() => void apply(app)}
              >
                {busy === app.id
                  ? "Updating…"
                  : app.update
                    ? "Update"
                    : "Add to catalog"}
              </button>
            ) : (
              <span class="text-xs text-ink-400">
                {app.localVersion === app.version
                  ? "Current"
                  : "Local " + app.localVersion}
              </span>
            )}
          </div>
          {busy === app.id && (
            <div
              role="progressbar"
              aria-label={`Updating ${app.name}`}
              aria-valuetext="Update in progress"
              class="mt-2 h-1.5 overflow-hidden rounded-full bg-tint-strong"
            >
              <div class="marketplace-update-progress h-full w-2/5 rounded-full bg-accent-blue" />
            </div>
          )}
        </div>
      ))}
      {feedback && (
        <p role="status" class="text-xs text-ink-200">
          {feedback}
        </p>
      )}
    </section>
  );
}
