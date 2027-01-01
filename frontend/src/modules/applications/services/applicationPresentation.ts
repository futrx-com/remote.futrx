import { textFormatService } from "@/core/services/textFormatService.ts";
import type {
  AppApplication,
  AppApplicationPermission,
  AppInstance,
  AppPackage,
  AppPackageInstall,
  AppScope,
} from "@/modules/applications/models/application.ts";
import { RESERVED_PERMISSION_ACTIONS } from "@/modules/applications/constants/permissions.ts";
import { formatBytesShort } from "@/core/services/bytes.ts";

export interface CatalogInstallationState {
  installedApplicationIds: Set<string>;
  failedApplicationIds: Set<string>;
}

// Catalog cards distinguish completed installs from failed attempts: working
// instances disable installation, while failed ones offer the existing retry
// workflow. Keep both sets because persisted data may contain both states and
// the installed state must continue to win in the renderer.
export function catalogInstallationState(
  instances: AppInstance[],
): CatalogInstallationState {
  const installedApplicationIds = new Set<string>();
  const failedApplicationIds = new Set<string>();
  for (const instance of instances) {
    const target =
      instance.status === "error"
        ? failedApplicationIds
        : installedApplicationIds;
    target.add(instance.applicationId);
  }
  return { installedApplicationIds, failedApplicationIds };
}

// Whether installing this application put anything in a container.
//
// The answer comes from the server's layout detection. An application not in the catalog yet keeps
// the historical service presentation until the catalog finishes loading.
export function hasContainer(application: AppApplication | undefined): boolean {
  return application?.needsContainer ?? true;
}

// Whether this application binds a host port, which is what the port row and the
// credentials panel are about.
export function hasPortBinding(
  application: AppApplication | undefined,
): boolean {
  return application?.needsPort ?? true;
}

// Only completed installs have a lifecycle action. Error/installing records
// are attempts: retrying them goes through Install so partial state is cleaned
// up before a fresh instance is created.
export function instanceLifecycleAction(
  status: AppInstance["status"],
): "start" | "stop" | null {
  if (status === "running") return "stop";
  if (status === "stopped") return "start";
  return null;
}

// A failed install can be persisted before target/port resolution finishes.
// Catalog capability alone therefore cannot prove that the row has usable
// connection details.
export function hasAssignedConnection(
  instance: AppInstance,
  application: AppApplication | undefined,
): boolean {
  return (
    hasPortBinding(application) &&
    (instance.containerName ?? "").trim() !== "" &&
    instance.internalPort > 0 &&
    instance.externalPort > 0 &&
    (instance.bindAddress ?? "").trim() !== ""
  );
}

// Whether this copy's installed version has a FutrX app, and so a log.
export function hasFutrxApp(instance: AppInstance): boolean {
  return !!instance.futrxApp?.build;
}

/**
 * What a recorded problem means for a copy that is not a failed attempt. A
 * FutrX app keeps running its previous version after a failed update, and is
 * closed before its server is asked to stop.
 */
export function instanceProblem(
  instance: AppInstance,
): { message: string; retryStop: boolean } | null {
  if (!instance.error) return null;
  if (instance.status === "error")
    return {
      message:
        "This attempt failed. Retry the installation or uninstall the failed attempt.",
      retryStop: false,
    };
  if (!hasFutrxApp(instance)) return null;
  return instance.status === "stopped"
    ? {
        message:
          "The app is closed, but Remote could not confirm that it stopped running.",
        retryStop: true,
      }
    : {
        message:
          "The last update did not start, so the previous version is still running.",
        retryStop: false,
      };
}

// The line shown in place of the port row for an application that has no port.
export function instanceSummary(
  application: AppApplication | undefined,
  running: boolean,
): string {
  if (application?.futrxApp) {
    return running
      ? "Runs in the project container. Open app opens it in a new tab."
      : "Not running. Start it to open it again.";
  }
  if (
    application &&
    hasContainer(application) &&
    !hasPortBinding(application)
  ) {
    return running
      ? "Infrastructure installed in its target container. Nothing is exposed."
      : "Infrastructure stopped. Start it to run it in its target container.";
  }
  if (application?.backend) {
    return running
      ? "Backend extension — a Go backend runs on the server, not in a container."
      : "Backend extension — stopped. Start it to run its Go backend.";
  }
  return running
    ? "Interface extension — nothing runs in a container. Its UI is loaded."
    : "Interface extension — nothing runs in a container. Start it to load its UI.";
}

/**
 * A stopped container copy catches up on its next start. Show the pending
 * version when the catalog has changed since that copy was provisioned.
 */
export function pendingUpgradeVersion(
  instance: AppInstance,
  application: AppApplication | undefined,
): string | null {
  if (
    !application ||
    !hasContainer(application) ||
    instance.status !== "stopped"
  )
    return null;
  if (
    !application.version ||
    application.version === instance.applicationVersion
  )
    return null;
  return application.version;
}

export function uninstallConsequence(
  instance: AppInstance,
  application: AppApplication | undefined,
): string {
  // The installed copy can still own files dropped by a newer release.
  const commands = application?.container || instance.containerBuildVersion;
  const skills =
    instance.scope === "project" &&
    (application?.skills?.length || instance.managedSkills);
  if (
    !hasContainer(application) &&
    !commands &&
    !skills &&
    !(instance.scope === "global" && instance.containerName)
  ) {
    return `“${instance.name}” stops contributing to the interface, and any backend it runs is stopped and its data deleted. Nothing is removed from any container.`;
  }
  const port = hasAssignedConnection(instance, application)
    ? ` The host port ${instance.bindAddress}:${instance.externalPort} is released.`
    : "";
  if (instance.scope === "global") {
    return `The dedicated container for “${instance.name}” and all its data will be deleted.${port}`;
  }
  const files = [commands && "commands", skills && "skills"]
    .filter(Boolean)
    .join(" and ");
  const managed = files
    ? ` Remote deletes the app’s managed ${files}, including local edits and replacements.`
    : "";
  const cleanup = application?.uninstall
    ? " Its cleanup script removes application-owned packages and files."
    : managed
      ? ""
      : " Installed packages and data stay in the project container.";
  const saved =
    hasFutrxApp(instance) && !application?.uninstall
      ? " What you saved in the app stays in the project workspace."
      : "";
  return `“${instance.name}” will be uninstalled from the project container.${managed}${cleanup}${saved}${port}`;
}

/**
 * Where this app can actually be installed. It is the first thing to say about
 * a package listed on a page about global applications: a project-only app is
 * in this catalog but cannot be installed here, and a row that omitted that
 * would be claiming otherwise by silence.
 */
export function packageScopes(pkg: AppPackage, viewing: AppScope): string {
  const scopes = pkg.scopes ?? [];
  const global = scopes.includes("global");
  const project = scopes.includes("project");
  if (!global && !project)
    return "Declares no scope, so it cannot be installed.";
  if (global && project) {
    // "Here, and in every other project" is a sentence only a project page can
    // say. Settings is not standing in a project, so from there the two scopes
    // are named rather than pointed at — the reader is told where the app goes,
    // not that it goes where they already are.
    return viewing === "project"
      ? "Installs here, and in every other project — it offers both scopes."
      : "Installs globally, or inside a project.";
  }
  if (global) {
    return viewing === "global"
      ? "Installs globally only — from this page."
      : "Installs globally only — not in a project. Use Settings → Applications.";
  }
  return viewing === "project"
    ? "Installs inside a project — including this one, from the list below."
    : "Installs inside a project only — from that project's Containers → Applications.";
}

/** Where this package is installed right now, in the operator's words. */
export function describeInstalls(pkg: AppPackage): string {
  const installs = pkg.installs ?? [];
  const where = installs.map((install) =>
    install.scope === "project" ? `project ${install.projectId}` : "globally",
  );
  return `Installed ${where.join(", ")}.`;
}

/**
 * What removing a package costs, in one line under the dialog title. Removing
 * one that is still installed has to uninstall those copies first — otherwise
 * they would point at a catalog entry that no longer exists — and that is real
 * destruction, so it is said before the operator agrees rather than after.
 */
export function packageRemovalSummary(installs: AppPackageInstall[]): string {
  if (installs.length === 0) return "The package is deleted from this server.";
  return `${installs.length} installed ${textFormatService.plural(
    installs.length,
    "copy",
    "copies",
  )} will be uninstalled first.`;
}

/** The confirm button, named for everything it does and not just the last bit. */
export function packageRemovalConfirmLabel(
  installs: AppPackageInstall[],
): string {
  return installs.length > 0 ? "Uninstall and remove" : "Remove";
}

/**
 * How far the removal reaches, said from the page the operator is standing on.
 * There is one catalog, so removing from a project removes for every project.
 */
export function packageRemovalReach(viewing: AppScope): string {
  return viewing === "project"
    ? "every project on this server"
    : "the whole server";
}

/** One copy the removal will take down, as the dialog lists it. */
export function describeRemovedInstall(install: AppPackageInstall): string {
  return install.scope === "project"
    ? `in project ${install.projectId}`
    : "installed globally";
}

/**
 * How many packages the server holds, beside the heading. A listing that
 * failed is counted as neither: "none yet" would state the one thing the
 * request never established, and it is the answer an operator is most likely
 * to act on by adding a release that is already there.
 */
export function packageCountLabel(count: number, failed: boolean): string {
  if (failed) return "could not be listed";
  if (count === 0) return "none yet";
  return `${count} ${textFormatService.plural(count, "package")}`;
}

/** Enough provenance to tell two additions of the same app apart. */
export function packageSummary(pkg: AppPackage): string {
  const parts: string[] = [];
  if (pkg.uploadedAt) {
    parts.push(`added ${new Date(pkg.uploadedAt * 1000).toLocaleString()}`);
  }
  if (pkg.uploadedBy) parts.push(`by ${pkg.uploadedBy}`);
  if (pkg.size) parts.push(formatBytesShort(pkg.size));
  return parts.join(" · ");
}

export interface ApplicationPermissionRow {
  key: string;
  description: string;
  scopeLabel: "Project" | "Server-wide";
  /** Set for the reserved actions that gate opening the application. */
  note?: string;
}

const RESERVED_ACTION_NOTE = "Required to open this application";

// Read-only summary of what the application asks the server to register as
// permissions. Empty when it declares none, so callers render nothing.
export function describePermissions(
  application: AppApplication | undefined,
): ApplicationPermissionRow[] {
  return (application?.permissions ?? []).map(
    (permission: AppApplicationPermission) => ({
      key: `app.${application?.id}.${permission.action}`,
      description: permission.description,
      scopeLabel: permission.scope === "platform" ? "Server-wide" : "Project",
      note: RESERVED_PERMISSION_ACTIONS.includes(permission.action)
        ? RESERVED_ACTION_NOTE
        : undefined,
    }),
  );
}
