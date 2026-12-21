import type { ApplicationDirectoryCard } from "@/modules/applications/models/application.ts";
import { useState } from "preact/hooks";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { useMarketplaceActions } from "@/modules/applications/hooks/useMarketplaceActions.ts";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { EmptyState } from "@/core/ui/EmptyState.tsx";
import { ExtensionSlot } from "./ExtensionSlot.tsx";
import { ApplicationPermissions } from "./ApplicationPermissions.tsx";
import { InstallControl } from "./ApplicationCatalog.tsx";
import { InstalledRow } from "./InstalledApplications.tsx";
import { ReleaseButton } from "./MarketplaceApplications.tsx";
import { ChevronDown, ChevronRight } from "@/core/ui/icons.tsx";
import { IconButton } from "@/core/ui/IconButton.tsx";
import {
  InstallLocations,
  RemovePackageButton,
} from "./ApplicationPackages.tsx";
import { DeveloperMode } from "./DeveloperMode.tsx";
import { AppIcon } from "./AppIcon.tsx";

export function ApplicationsSection({
  controller,
  projectNames,
}: {
  controller: ApplicationsController;
  projectNames?: ReadonlyMap<string, string>;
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
        class="inline-flex gap-1 rounded-lg bg-tint p-1"
      >
        {(["installed", "marketplace"] as const).map((key) => (
          <button
            key={key}
            type="button"
            aria-pressed={key === view}
            onClick={() => setView(key)}
            class={`rounded-md px-3 py-1.5 text-[13px] font-medium ${key === view ? "bg-tint-strong text-ink-50" : "text-ink-300 hover:text-ink-100"}`}
          >
            {key === "installed"
              ? "Installed"
              : server
                ? "Marketplace"
                : "Available"}
          </button>
        ))}
      </div>
      {server && controller.managesPackages && installed && (
        <DeveloperMode controller={controller} />
      )}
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
            projectNames={projectNames}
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
  projectNames,
}: {
  app: ApplicationDirectoryCard;
  controller: ApplicationsController;
  actions: ReturnType<typeof useMarketplaceActions>;
  installedView: boolean;
  projectNames?: ReadonlyMap<string, string>;
}) {
  const [expanded, setExpanded] = useState(false);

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
    <article class="rounded-xl border border-line bg-surface p-4 transition-colors hover:border-line-strong">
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
            {(application?.private || pkg?.private) &&
              " · Private · Unverified"}
            {instances.some((copy) => copy.blocked)
              ? " · Blocked"
              : pkg?.error || failed || run?.state === "failed"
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
            <IconButton
              size="lg"
              aria-expanded={expanded}
              label={`${expanded ? "Hide" : "Show"} details for ${app.name}`}
              title={expanded ? "Hide details" : "Show details"}
              onClick={() => setExpanded(!expanded)}
            >
              {expanded ? (
                <ChevronDown class="w-4 h-4" />
              ) : (
                <ChevronRight class="w-4 h-4" />
              )}
            </IconButton>
          ) : scope === "project" && !installedHere ? (
            installControl
          ) : app.installed && !release?.update && !release?.available ? (
            <span class="text-xs text-ink-400">
              {scope === "global" ? "On server" : "Installed"}
            </span>
          ) : null}
        </div>
      </div>
      {actions.busy === app.id && (
        <div
          role="progressbar"
          aria-label={`Updating ${app.name}`}
          aria-valuetext="Update in progress"
          class="mt-2 h-1.5 overflow-hidden rounded-full bg-tint-strong"
        >
          <div class="marketplace-update-progress h-full w-2/5 rounded-full bg-accent-blue" />
        </div>
      )}
      {!installedView && release?.blocked && (
        <p role="alert" class="mt-1.5 text-xs text-accent-red">
          Blocked by FutrX: {release.blocked}
        </p>
      )}
      {!installedView && description && (
        <p class="mt-1.5 text-xs text-ink-300">{description}</p>
      )}
      {!installedView && (
        <ApplicationPermissions application={application} class="mt-2" />
      )}
      {installedView && expanded && (
        <div class="mt-3 space-y-3 border-t border-line pt-3">
          {description && <p class="text-xs text-ink-300">{description}</p>}
          {pkg?.error && (
            <p role="alert" class="text-xs text-accent-red">
              {pkg.error}
            </p>
          )}
          {scope === "global" && pkg && (
            <div class="space-y-1.5">
              <h4 class="text-xs font-medium text-ink-300">Installations</h4>
              {pkg.installs?.length ? (
                <InstallLocations
                  installs={pkg.installs}
                  projectNames={projectNames}
                />
              ) : (
                <p class="text-xs text-ink-400">No installations yet.</p>
              )}
            </div>
          )}
          <ApplicationPermissions application={application} />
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
            <RemovePackageButton
              pkg={pkg}
              controller={controller}
              projectNames={projectNames}
            />
          )}
        </div>
      )}
    </article>
  );
}
