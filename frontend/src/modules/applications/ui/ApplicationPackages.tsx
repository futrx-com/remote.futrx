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
}: {
  pkg: AppPackage;
  controller: ApplicationsController;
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
      message: <RemovalConsequences installs={installs} scope={scope} />,
      confirmLabel: packageRemovalConfirmLabel(installs),
      pendingLabel: "Removing…",
      tone: "danger",
      action: () => controller.removePackage(pkg.id, installs.length > 0),
    });
  };

  return (
    <button
      type="button"
      class="text-xs text-accent-red"
      onClick={() => void remove()}
    >
      Remove from server
    </button>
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
}: {
  installs: AppPackageInstall[];
  scope: AppScope;
}) {
  const { packageRemovalReach, describeRemovedInstall } =
    useApplicationPresentation();

  return (
    <>
      It disappears from the catalog for {packageRemovalReach(scope)} and can no
      longer be installed. If it is in the marketplace, Add to server brings it
      back.
      {installs.length > 0 && (
        <>
          <span class="mt-2 block">Uninstalling first removes:</span>
          <ul class="mt-1 space-y-0.5">
            {installs.map((install) => (
              <li key={install.instanceId} class="font-mono text-[11.5px]">
                · {install.name} {describeRemovedInstall(install)}
              </li>
            ))}
          </ul>
          <span class="mt-2 block">
            Anything those copies provisioned in a container — a database and
            its data included — goes with them.
          </span>
        </>
      )}
    </>
  );
}
