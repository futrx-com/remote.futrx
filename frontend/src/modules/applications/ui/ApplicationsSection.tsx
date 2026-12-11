import { MarketplaceApplications } from "./MarketplaceApplications.tsx";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { useMemo } from "preact/hooks";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { ExtensionSlot } from "@/modules/applications/ui/ExtensionSlot.tsx";
import { AlertCircle } from "@/core/ui/icons.tsx";
import { ApplicationPackages } from "@/modules/applications/ui/ApplicationPackages.tsx";
import { CatalogGrid } from "@/modules/applications/ui/ApplicationCatalog.tsx";
import { InstalledList } from "@/modules/applications/ui/InstalledApplications.tsx";

export function ApplicationsSection({
  controller,
}: {
  controller: ApplicationsController;
}) {
  const { catalogInstallationState } = useApplicationPresentation();

  const { scope, catalog, instances } = controller;

  // Only applications that support this scope are installable here.
  const installable = useMemo(
    () => catalog.filter((application) => application.scopes.includes(scope)),
    [catalog, scope],
  );

  // One instance per application per scope. A failed install is not an installation:
  // it is an attempt that left an error to read, so its card offers a retry
  // rather than claiming the application is installed.
  const { installedApplicationIds, failedApplicationIds } = useMemo(
    () => catalogInstallationState(instances),
    [instances],
  );

  return (
    <div class="space-y-5">
      {controller.error && (
        <div class="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <AlertCircle class="w-4 h-4 mt-0.5 flex-none text-accent-red" />
          <div class="text-accent-red break-words">{controller.error}</div>
        </div>
      )}

      {scope === "global" && controller.managesPackages && (
        <MarketplaceApplications controller={controller} />
      )}
      <section class="space-y-3">
        <div class="flex flex-wrap items-end justify-between gap-2">
          <div>
            <h2 class="text-[15px] font-semibold text-ink-50">
              Installed applications
            </h2>
            <p class="mt-0.5 text-[12px] text-ink-400">
              Running services and their connection details
            </p>
          </div>
          <span class="rounded-full border border-line bg-surface px-2.5 py-1 text-[11.5px] text-ink-300 tabular-nums">
            {instances.length} {instances.length === 1 ? "app" : "apps"}
          </span>
        </div>
        <InstalledList controller={controller} />
      </section>

      {/* Uploading extends the server-wide catalog, so it sits above the grid
          it feeds rather than inside it. It is shown wherever an admin manages
          applications — Settings and every project — because the catalog they
          are looking at is the same one either way. */}
      {controller.managesPackages && (
        <ApplicationPackages controller={controller} />
      )}

      <section class="space-y-3">
        <div class="flex flex-wrap items-end justify-between gap-2">
          <div>
            <h2 class="text-[15px] font-semibold text-ink-50">
              Application catalog
            </h2>
            <p class="mt-0.5 text-[12px] text-ink-400">
              Add services to this {scope === "global" ? "server" : "project"}
            </p>
          </div>
          <span class="rounded-full border border-line bg-surface px-2.5 py-1 text-[11.5px] text-ink-300 tabular-nums">
            {installable.length} available
          </span>
        </div>
        <CatalogGrid
          applications={installable}
          installedIds={installedApplicationIds}
          failedIds={failedApplicationIds}
          controller={controller}
        />
      </section>

      <ExtensionSlot
        name={EXTENSION_SLOTS.applicationsPanel}
        scope={scope}
        projectId={controller.projectId}
        class="block"
      />

      <p class="text-[11.5px] text-ink-400 leading-relaxed">
        {scope === "global"
          ? "Global applications run in their own container and are shared across the whole server."
          : "Project applications run inside this project's container. They are reachable on the host port below and, inside the project, on the LXD bridge."}{" "}
        Each app is exposed on a host port chosen to avoid conflicts (e.g.
        PostgreSQL <span class="font-mono">5432</span> inside →{" "}
        <span class="font-mono">5433</span> outside).
      </p>
    </div>
  );
}
