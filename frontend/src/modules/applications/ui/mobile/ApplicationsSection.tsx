import { View } from "react-native";
import { useState } from "react";
import type { ApplicationDirectoryCard } from "@/modules/applications/models/application.ts";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { useMarketplaceActions } from "@/modules/applications/hooks/useMarketplaceActions.ts";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";
import { ExtensionSlot } from "@/modules/applications/ui/mobile/ExtensionSlot.tsx";
import { ApplicationPermissions } from "@/modules/applications/ui/mobile/ApplicationPermissions.tsx";
import { InstallControl } from "@/modules/applications/ui/mobile/ApplicationCatalog.tsx";
import { InstalledRow } from "@/modules/applications/ui/mobile/InstalledApplications.tsx";
import { ReleaseButton } from "@/modules/applications/ui/mobile/MarketplaceApplications.tsx";
import { IconButton } from "@/core/ui/mobile/IconButton.tsx";
import { Ico } from "@/core/ui/mobile/Ico";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import {
  InstallLocations,
  RemovePackageButton,
} from "@/modules/applications/ui/mobile/ApplicationPackages.tsx";
import { AppIcon } from "@/modules/applications/ui/mobile/AppIcon.tsx";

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
    <Div className="space-y-3">
      <Div
        accessibilityRole="tablist"
        className="inline-flex gap-1 self-start rounded-lg bg-tint p-1"
      >
        {(["installed", "marketplace"] as const).map((key) => (
          <Button
            key={key}
            accessibilityState={{ selected: key === view }}
            onClick={() => setView(key)}
            className={`rounded-md px-3 py-1.5 text-[13px] font-medium ${key === view ? "bg-tint-strong text-ink-50" : "text-ink-300"}`}
          >
            {key === "installed"
              ? "Installed"
              : server
                ? "Marketplace"
                : "Available"}
          </Button>
        ))}
      </Div>
      {errors.length > 0 && (
        <Div accessibilityRole="alert" className="space-y-1">
          {errors.map((error, i) => (
            <Span key={i} className="text-xs text-accent-red">
              {error}
            </Span>
          ))}
          {!!marketplace?.error && (
            <Button
              onClick={actions.refresh}
              className="self-start text-xs text-accent-red"
            >
              Retry marketplace
            </Button>
          )}
        </Div>
      )}
      {!!actions.feedback && (
        <Span accessibilityRole="summary" className="text-xs text-ink-200">
          {actions.feedback}
        </Span>
      )}
      <Div className="space-y-2">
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
      </Div>
      <ExtensionSlot
        name={EXTENSION_SLOTS.applicationsPanel}
        scope={controller.scope}
        projectId={controller.projectId}
        className="block"
      />
    </Div>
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
    <Div className="rounded-xl border border-line bg-surface p-4">
      <Div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <Div className="flex-none text-ink-300">
          <AppIcon application={application ?? app} className="h-5 w-5" />
        </Div>
        <View className="min-w-0 flex-1">
          <Span
            accessibilityRole="header"
            className="text-[13px] font-medium text-ink-50"
          >
            {app.name}
          </Span>
          <Span className="text-xs text-ink-400">
            {version ? "Version " + version : "Version unknown"}
            {pkg?.error || failed || run?.state === "failed"
              ? " · Needs attention"
              : run?.state === "running"
                ? " · Installing"
                : ""}
          </Span>
        </View>
        <Div className="flex flex-wrap items-center gap-2">
          {release && (release.update || release.available) && (
            <ReleaseButton release={release} actions={actions} />
          )}
          {installedView ? (
            <IconButton
              size="lg"
              accessibilityState={{ expanded }}
              label={`${expanded ? "Hide" : "Show"} details for ${app.name}`}
              title={expanded ? "Hide details" : "Show details"}
              onClick={() => setExpanded(!expanded)}
            >
              <Ico
                name={expanded ? "ChevronDown" : "ChevronRight"}
                className="h-4 w-4"
              />
            </IconButton>
          ) : scope === "project" && !installedHere ? (
            installControl
          ) : app.installed && !release?.update && !release?.available ? (
            <Span className="text-xs text-ink-400">
              {scope === "global" ? "On server" : "Installed"}
            </Span>
          ) : null}
        </Div>
      </Div>
      {actions.busy === app.id && (
        <Div
          accessibilityRole="progressbar"
          accessibilityLabel={`Updating ${app.name}`}
          className="mt-2 h-1.5 overflow-hidden rounded-full bg-tint-strong"
        >
          <Div className="h-full w-2/5 rounded-full bg-accent-blue" />
        </Div>
      )}
      {!installedView && !!description && (
        <Span className="mt-1.5 text-xs text-ink-300">{description}</Span>
      )}
      {!installedView && (
        <ApplicationPermissions application={application} className="mt-2" />
      )}
      {installedView && expanded && (
        <Div className="mt-3 space-y-3 border-t border-line pt-3">
          {!!description && (
            <Span className="text-xs text-ink-300">{description}</Span>
          )}
          {!!pkg?.error && (
            <Span accessibilityRole="alert" className="text-xs text-accent-red">
              {pkg.error}
            </Span>
          )}
          {scope === "global" && pkg && (
            <Div className="space-y-1.5">
              <Span className="text-xs font-medium text-ink-300">
                Installations
              </Span>
              {pkg.installs?.length ? (
                <InstallLocations
                  installs={pkg.installs}
                  projectNames={projectNames}
                />
              ) : (
                <Span className="text-xs text-ink-400">
                  No installations yet.
                </Span>
              )}
            </Div>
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
        </Div>
      )}
    </Div>
  );
}
