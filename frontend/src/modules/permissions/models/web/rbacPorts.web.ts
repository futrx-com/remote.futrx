import type {
  EffectivePermissionSnapshot,
  RbacAccountTarget,
} from "@/modules/permissions/models/web/rbac.web.ts";

/** What permission checks need from the backend, independent of HTTP. */
export interface PermissionLookupApi {
  effective(projectId?: string): Promise<Record<string, boolean>>;
  listAccountTargets(): Promise<RbacAccountTarget[]>;
}

export interface PermissionLookup {
  effectiveSnapshot(projectId?: string): Promise<EffectivePermissionSnapshot>;
  accountTargets(): Promise<RbacAccountTarget[]>;
}
