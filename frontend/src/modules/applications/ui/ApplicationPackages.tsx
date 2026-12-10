import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import type {
  AppPackage,
  AppPackageInstall,
  AppScope,
} from "@/modules/applications/models/application.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";

import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { Boxes, Trash } from "@/core/ui/icons.tsx";

/**
 * The applications this server's catalog holds beyond its binary: marketplace
 * releases an administrator added under Marketplace releases (and any package
 * uploaded before uploads were removed).
 *
 * Packages are stored in the server's state directory rather than in its
 * binary, which is what makes them survive an update: updating replaces the
 * program and leaves stored applications, their installed instances and their
 * settings exactly where they were.
 *
 * Releases arrive only through Marketplace releases. This list is where an
 * administrator sees what they added and removes it again.
 */
export function ApplicationPackages({
  controller,
}: {
  controller: ApplicationsController;
}) {
  const {
    packageRemovalSummary,
    packageRemovalConfirmLabel,
    packageCountLabel,
  } = useApplicationPresentation();

  const confirm = useConfirm();

  const { packages, packagesError, scope } = controller;

  const remove = async (pkg: AppPackage) => {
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
    <div class="space-y-2.5">
      <div class="space-y-0.5">
        <div class="flex items-center gap-2">
          <h3 class="text-[13px] font-medium text-ink-100">
            Apps on this server
          </h3>
          <span class="text-[11.5px] text-ink-400">
            {packageCountLabel(packages.length, !!packagesError)}
          </span>
        </div>
        <p class="text-[11.5px] text-ink-400 leading-relaxed">
          Added from Marketplace releases. Each one installs only at the scopes
          it declares.
        </p>
        {packagesError && (
          <p class="text-[11.5px] text-accent-red break-words whitespace-pre-wrap">
            The apps on this server could not be listed: {packagesError}
          </p>
        )}
      </div>

      {packages.length > 0 && (
        <div class="space-y-1.5">
          {packages.map((pkg) => (
            <PackageRow
              key={pkg.id}
              pkg={pkg}
              scope={scope}
              onRemove={() => void remove(pkg)}
            />
          ))}
        </div>
      )}
    </div>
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
      longer be installed. If it is in the marketplace, Add to catalog brings it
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

function PackageRow({
  pkg,
  scope,
  onRemove,
}: {
  pkg: AppPackage;
  scope: AppScope;
  onRemove: () => void;
}) {
  const { packageScopes, describeInstalls, packageSummary } =
    useApplicationPresentation();

  return (
    <div class="rounded-md border border-white/[0.08] bg-white/[0.03] px-3 py-2 flex items-start gap-2.5">
      <Boxes class="w-4 h-4 mt-0.5 flex-none text-ink-300" />
      <div class="min-w-0 flex-1">
        <div class="flex items-center gap-2 flex-wrap">
          <span class="text-[13px] text-ink-50 truncate">
            {pkg.name || pkg.id}
          </span>
          <span class="text-[10.5px] font-mono text-ink-400">{pkg.id}</span>
          {pkg.version && (
            <span class="text-[10.5px] font-mono text-ink-400">
              {pkg.version}
            </span>
          )}
        </div>
        <p class="mt-0.5 text-[11.5px] text-ink-400">
          {packageScopes(pkg, scope)}
        </p>
        {(pkg.installs?.length ?? 0) > 0 && (
          <p class="mt-0.5 text-[11.5px] text-ink-300">
            {describeInstalls(pkg)}
          </p>
        )}
        <p class="mt-0.5 text-[11.5px] text-ink-400">{packageSummary(pkg)}</p>
        {pkg.error && (
          <p class="mt-1 text-[11.5px] text-accent-red break-words whitespace-pre-wrap">
            Not in the catalog: {pkg.error}
          </p>
        )}
      </div>
      <button
        type="button"
        onClick={onRemove}
        title="Remove this application from the server"
        aria-label={`Remove ${pkg.name || pkg.id}`}
        class="h-7 w-7 flex-none rounded text-ink-400 hover:text-accent-red hover:bg-white/[0.08] grid place-items-center"
      >
        <Trash class="w-3.5 h-3.5" />
      </button>
    </div>
  );
}
