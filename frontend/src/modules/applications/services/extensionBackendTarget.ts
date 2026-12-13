import { API_ROUTES } from "@/core/constants/routes.ts";
import type { AppBackendInstance } from "@/modules/applications/models/application.ts";
import type { ExtensionBackendTarget } from "@/modules/applications/models/extension.ts";

/**
 * Owns the invariant that every backend call resolves to one running install
 * before a URL is constructed. Selection order is part of the extension API:
 * explicit instance, matching project, global install, then first install.
 */
export class ExtensionBackendTargets {
  private readonly currentInstances: () => AppBackendInstance[];
  private readonly applicationId: string;

  constructor(
    applicationId: string,
    backends: AppBackendInstance[] | (() => AppBackendInstance[]),
  ) {
    this.applicationId = applicationId;
    const snapshot = typeof backends === "function" ? backends : () => backends;
    this.currentInstances = snapshot;
  }

  get instances(): AppBackendInstance[] {
    return [...this.currentInstances()];
  }

  url(path: string, target?: ExtensionBackendTarget): string {
    const instance = this.resolve(target);
    return instance.scope === "project" && instance.projectId
      ? API_ROUTES.projects.applicationBackend(
          instance.projectId,
          instance.instanceId,
          path,
        )
      : API_ROUTES.applications.backend(instance.instanceId, path);
  }

  private resolve(target?: ExtensionBackendTarget): AppBackendInstance {
    if (!this.instances.length) {
      throw new Error(`${this.applicationId} has no running backend to call`);
    }
    if (target?.instanceId) {
      const chosen = this.instances.find(
        (candidate) => candidate.instanceId === target.instanceId,
      );
      if (!chosen) {
        throw new Error(
          `${this.applicationId} has no running backend with id ${target.instanceId}`,
        );
      }
      return chosen;
    }

    // A project id is a preference, not a filter: an extension passing
    // `context.projectId` wants "this project's backend, or the server-wide
    // one", which is exactly how the same extension is scoped on screen.
    if (target?.projectId) {
      const inProject = this.instances.find(
        (candidate) => candidate.projectId === target.projectId,
      );
      if (inProject) return inProject;
    }
    return (
      this.instances.find((candidate) => candidate.scope === "global") ??
      this.instances[0]
    );
  }
}
