import { IconButton } from "@/core/ui/web/IconButton.tsx";
import { Folder, Server, Trash } from "@/core/ui/web/icons.tsx";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import type {
  AppPackage,
  AppPackageInstall,
  AppScope,
} from "@/modules/applications/models/application.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";

import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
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
    // Removing a package that is still installed has to uninstall those copies
    // first — otherwise they would point at a catalog entry that no longer
    // exists. That is real destruction, so the dialog names every copy it will
    // take down rather than asking the operator to go and find them.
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
      <Trash className="h-4 w-4" />
    </IconButton>
  );
}

/**
 * Everything the removal destroys, named rather than counted. The copies are
 * listed because "uninstall it everywhere first" is useless advice without an
 * "everywhere", and the container warning is last because it is the part that
 * cannot be undone by adding the release again.
 */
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
    <>
      It disappears from the catalog for {packageRemovalReach(scope)} and can no
      longer be installed. If it is in the marketplace, Add to server brings it
      back.
      {installs.length > 0 && (
        <>
          <span className="mt-2 block">Uninstalling first removes:</span>
          <InstallLocations installs={installs} projectNames={projectNames} />
          <span className="mt-2 block">
            Remote deletes dedicated containers and their data. In projects, it
            removes managed commands and skills, including local edits and
            replacements.
          </span>
        </>
      )}
    </>
  );
}

export function InstallLocations({
  installs,
  projectNames,
}: {
  installs: AppPackageInstall[];
  projectNames?: ReadonlyMap<string, string>;
}) {
  return (
    <ul className="space-y-1">
      {installs.map((copy) => {
        const global = copy.scope === "global";
        const Icon = global ? Server : Folder;
        const name = global
          ? "Server-wide"
          : projectNames?.get(copy.projectId ?? "") ||
            (copy.name
              ? `Unavailable project (${copy.name})`
              : "Unavailable project");
        return (
          <li
            key={copy.instanceId}
            className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-md bg-tint px-2.5 py-2 text-xs"
          >
            <Icon className="h-3.5 w-3.5 shrink-0 text-ink-400" />
            <span
              className="min-w-0 flex-1 break-words text-ink-100"
              title={global ? undefined : copy.projectId}
            >
              {name}
            </span>
            <span className="font-mono text-ink-300">
              {copy.applicationVersion
                ? "Version " + copy.applicationVersion
                : "Version unknown"}
            </span>
            <span className="inline-flex items-center gap-1.5 capitalize text-ink-300">
              <span
                aria-hidden="true"
                className={`h-1.5 w-1.5 rounded-full ${{ running: "bg-accent-green", stopped: "bg-ink-400", error: "bg-accent-red", installing: "bg-accent-blue" }[copy.status]}`}
              />
              {copy.status}
            </span>
          </li>
        );
      })}
    </ul>
  );
}
