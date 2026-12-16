import type {
  EffectivePermissionSnapshot,
  RbacAccountTarget,
} from "@/modules/permissions/models/web/rbac.web.ts";
import type {
  PermissionLookup,
  PermissionLookupApi,
} from "@/modules/permissions/models/web/rbacPorts.web.ts";

/** Permission hints fail closed; an unavailable account catalog has no suggestions. */
export class PermissionLookupService implements PermissionLookup {
  private readonly api: PermissionLookupApi;

  constructor(api: PermissionLookupApi) {
    this.api = api;
  }

  async effectiveSnapshot(
    projectId?: string,
  ): Promise<EffectivePermissionSnapshot> {
    try {
      const values = await this.api.effective(projectId);
      return { scope: projectId, values };
    } catch {
      return { scope: projectId, values: {} };
    }
  }

  async accountTargets(): Promise<RbacAccountTarget[]> {
    try {
      return await this.api.listAccountTargets();
    } catch {
      return [];
    }
  }
}
