import type {
  AppPackage,
  AppPackageInstall,
  AppScope,
} from "@/modules/applications/models/application.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { IconButton } from "@/core/ui/mobile/IconButton.tsx";

export function RemovePackageButton({
  pkg,
  controller,
  projectNames,
}: {
  pkg: AppPackage;
  controller: ApplicationsController;
  projectNames?: ReadonlyMap<string, string>;
}) {
  const { packageRemovalSummary, packageRemovalConfirmLabel } =
    useApplicationPresentation();
  const confirm = useConfirm();
  const { scope } = controller;

  const remove = async () => {
    const installs = pkg.installs ?? [];
    // Removing a package that is still installed uninstalls those copies
    // first, so the dialog names every copy it will take down.
    await confirm({
      title: `Remove ${pkg.name || pkg.id}?`,
      description: packageRemovalSummary(installs),
      message: (
        <RemovalConsequences
          installs={installs}
          scope={scope}
          projectNames={projectNames}
        />
      ),
      confirmLabel: packageRemovalConfirmLabel(installs),
      pendingLabel: "Removing…",
      tone: "danger",
      action: () => controller.removePackage(pkg.id, installs.length > 0),
    });
  };

  return (
    <IconButton
      size="lg"
      tone="danger"
      label={`Remove ${pkg.name || pkg.id} from server`}
      title="Remove from server"
      onClick={() => void remove()}
    >
      <Ico name="Trash" className="h-4 w-4" />
    </IconButton>
  );
}

function RemovalConsequences({
  installs,
  scope,
  projectNames,
}: {
  installs: AppPackageInstall[];
  scope: AppScope;
  projectNames?: ReadonlyMap<string, string>;
}) {
  const { packageRemovalReach } = useApplicationPresentation();

  return (
    <Div className="gap-2">
      <Span>
        It disappears from the catalog for {packageRemovalReach(scope)} and can
        no longer be installed. If it is in the marketplace, Add to server
        brings it back.
      </Span>
      {installs.length > 0 && (
        <>
          <Span>Uninstalling first removes:</Span>
          <InstallLocations installs={installs} projectNames={projectNames} />
          <Span>
            Anything those copies provisioned in a container — a database and
            its data included — goes with them.
          </Span>
        </>
      )}
    </Div>
  );
}

const STATUS_DOT = {
  running: "bg-accent-green",
  stopped: "bg-ink-400",
  error: "bg-accent-red",
  installing: "bg-accent-blue",
} as const;

/** Every place a package is installed: the server, or one project's container. */
export function InstallLocations({
  installs,
  projectNames,
}: {
  installs: AppPackageInstall[];
  projectNames?: ReadonlyMap<string, string>;
}) {
  return (
    <Div className="gap-1">
      {installs.map((copy) => {
        const global = copy.scope === "global";
        const name = global
          ? "Server-wide"
          : projectNames?.get(copy.projectId ?? "") ||
            (copy.name
              ? `Unavailable project (${copy.name})`
              : "Unavailable project");
        return (
          <Div
            key={copy.instanceId}
            className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-md bg-tint px-2.5 py-2"
          >
            <Ico
              name={global ? "Server" : "Folder"}
              className="h-3.5 w-3.5 text-ink-400"
            />
            <Span className="min-w-0 flex-1 text-xs text-ink-100">{name}</Span>
            <Span className="font-mono text-xs text-ink-300">
              {copy.applicationVersion
                ? "Version " + copy.applicationVersion
                : "Version unknown"}
            </Span>
            <Div className="flex items-center gap-1.5">
              <Div
                className={`h-1.5 w-1.5 rounded-full ${STATUS_DOT[copy.status]}`}
              />
              <Span className="text-xs capitalize text-ink-300">
                {copy.status}
              </Span>
            </Div>
          </Div>
        );
      })}
    </Div>
  );
}
