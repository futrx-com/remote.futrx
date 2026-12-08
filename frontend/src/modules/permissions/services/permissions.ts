import { PermissionLookupService } from "@/modules/rbac/services/permissionLookupService.ts";
import { effectivePermissionsApi, permissionsApi } from "@/modules/permissions/transport/http/permissions.ts";
import { PERMISSIONS_CHANGED_EVENT } from "@/modules/rbac/constants/rbac.ts";
import { PermissionAdministrationService } from "@/modules/permissions/services/permissionAdministrationService.ts";
import { createPermissionAdministrationStore } from "@/modules/permissions/state/memory/permissionAdministrationStore.ts";

/** Constructed once per settings page mount, preserving the original hook lifetime. */
export function createPermissionAdministration() {
  const store = createPermissionAdministrationStore();
  const commands = new PermissionAdministrationService(
    permissionsApi,
    store,
    () => window.dispatchEvent(new Event(PERMISSIONS_CHANGED_EVENT)),
  );
  return { store, commands };
}

export const permissionLookup = new PermissionLookupService({
  effective: effectivePermissionsApi.effective,
  listAccountTargets: permissionsApi.listAccountTargets,
});
