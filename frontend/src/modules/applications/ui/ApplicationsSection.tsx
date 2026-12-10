import type { ApplicationDirectoryCard } from "@/modules/applications/models/application.ts";
import { useState } from "preact/hooks";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { useMarketplaceActions } from "@/modules/applications/hooks/useMarketplaceActions.ts";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { EmptyState } from "@/core/ui/EmptyState.tsx";
import { ExtensionSlot } from "./ExtensionSlot.tsx";
import { InstallControl } from "./ApplicationCatalog.tsx";
import { InstalledRow } from "./InstalledApplications.tsx";
import { ReleaseButton } from "./MarketplaceApplications.tsx";
import { RemovePackageButton } from "./ApplicationPackages.tsx";
import { AppIcon } from "./AppIcon.tsx";

export function ApplicationsSection({
  controller,
}: {
  controller: ApplicationsController;
}) {
  const [view, setView] = useState<"installed" | "marketplace">("installed");
  const { applicationDirectory } = useApplicationPresentation();
  const actions = useMarketplaceActions(controller);
  const { marketplace } = actions;
  const server = controller.scope === "global";
  const entries = applicationDirectory(
    controller.scope,
    controller.catalog,
    controller.instances,
    controller.packages,
    marketplace?.apps ?? [],
  );
  const installed = view === "installed";
  const visible = entries.filter((app) =>
    installed ? app.installed : app.listed,
  );
  const loading =
    controller.loading ||
    controller.catalogLoading ||
    (!installed && marketplace && !marketplace.loaded);
  const errors = [
    controller.error,
    server && controller.packagesError,
    marketplace?.error,
  ].filter(Boolean);
  return (
    <div class="space-y-3">
      <div
        role="group"
        aria-label="Application lists"
        class="inline-flex gap-1 rounded-lg bg-white/[0.04] p-1"
      >
        {(["installed", "marketplace"] as const).map((key) => (
          <button
            key={key}
            type="button"
            aria-pressed={key === view}
            onClick={() => setView(key)}
            class={`rounded-md px-3 py-1.5 text-[13px] font-medium ${key === view ? "bg-white/10 text-ink-50" : "text-ink-300 hover:text-ink-100"}`}
          >
            {key === "installed"
              ? "Installed"
              : server
                ? "Marketplace"
                : "Available"}
          </button>
        ))}
      </div>
      {errors.length > 0 && (
        <div role="alert" class="space-y-1 text-xs text-accent-red">
          {errors.map((error, i) => (
            <p key={i}>{error}</p>
          ))}
          {marketplace?.error && (
            <button type="button" onClick={actions.refresh}>
              Retry marketplace
            </button>
          )}
        </div>
      )}
      {actions.feedback && (
        <p role="status" class="text-xs text-ink-200">
          {actions.feedback}
        </p>
      )}
      <div class="space-y-2">
        {visible.map((app) => (
          <ApplicationCard
            key={view + app.id}
            app={app}
            controller={controller}
            actions={actions}
            installedView={installed}
          />
        ))}
        {!visible.length && !errors.length && (
          <EmptyState
            variant="dashed"
            text={
              loading
                ? "Loading applications…"
                : installed
                  ? server
                    ? "No apps installed on this server."
                    : "No apps installed in this project."
                  : "No apps available."
            }
          />
        )}
      </div>
      <ExtensionSlot
        name={EXTENSION_SLOTS.applicationsPanel}
        scope={controller.scope}
        projectId={controller.projectId}
        class="block"
      />
    </div>
  );
}

function ApplicationCard({
  app,
  controller,
  actions,
  installedView,
}: {
  app: ApplicationDirectoryCard;
  controller: ApplicationsController;
  actions: ReturnType<typeof useMarketplaceActions>;
  installedView: boolean;
}) {
  const [expanded, setExpanded] = useState(false);
  const { describeInstalls, packageScopes, packageSummary } =
    useApplicationPresentation();
  const { application, pkg, release, instances } = app;
  const { scope } = controller;
  const run = controller.installRuns.find(
    (item) => item.applicationId === app.id,
  );
  const failed = instances.some((copy) => copy.status === "error");
  const installedHere = instances.some((copy) => copy.status !== "error");
  const installControl = application?.scopes.includes(scope) && (
    <InstallControl
      application={application}
      controller={controller}
      installed={installedHere}
      failed={failed}
      run={run}
    />
  );
  const version = installedView
    ? app.version
    : release?.version || application?.version;
  const description = release?.description || application?.description;
  return (
    <article class="rounded-lg border border-white/10 bg-white/[0.025] px-3 py-2.5">
      <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <AppIcon
          application={application ?? app}
          class="h-5 w-5 shrink-0 text-ink-300"
        />
        <div class="min-w-0 flex-1">
          <h3 class="break-words text-[13px] font-medium text-ink-50">
            {app.name}
          </h3>
          <p class="text-xs text-ink-400">
            {version ? "Version " + version : "Version unknown"}
            {pkg?.error || failed || run?.state === "failed"
              ? " · Needs attention"
              : run?.state === "running"
                ? " · Installing"
                : ""}
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          {release && (release.update || release.available) && (
            <ReleaseButton release={release} actions={actions} />
          )}
          {installedView ? (
            <button
              type="button"
              aria-expanded={expanded}
              aria-label={`Manage ${app.name}`}
              onClick={() => setExpanded(!expanded)}
              class="rounded-control px-2 py-1.5 text-xs text-ink-300 hover:bg-white/10"
            >
              {expanded ? "Close" : "Manage"}
            </button>
          ) : scope === "project" && !installedHere ? (
            installControl
          ) : app.installed && !release?.update && !release?.available ? (
            <span class="text-xs text-ink-400">
              {scope === "global" ? "On server" : "Installed"}
            </span>
          ) : null}
        </div>
      </div>
      {!installedView && description && (
        <p class="mt-1.5 text-xs text-ink-300">{description}</p>
      )}
      {installedView && expanded && (
        <div class="mt-3 space-y-3 border-t border-white/10 pt-3">
          {description && <p class="text-xs text-ink-300">{description}</p>}
          {pkg?.error && (
            <p role="alert" class="text-xs text-accent-red">
              {pkg.error}
            </p>
          )}
          {scope === "global" && pkg && (
            <div class="space-y-1 text-xs text-ink-300">
              <p>{packageScopes(pkg, scope)}</p>
              {pkg.installs?.length ? <p>{describeInstalls(pkg)}</p> : null}
              <p class="text-ink-400">{packageSummary(pkg)}</p>
            </div>
          )}
          {installControl}
          {instances.map((instance) => (
            <InstalledRow
              key={instance.id}
              instance={instance}
              application={application}
              controller={controller}
            />
          ))}
          {scope === "global" && controller.managesPackages && pkg && (
            <RemovePackageButton pkg={pkg} controller={controller} />
          )}
        </div>
      )}
    </article>
  );
}
