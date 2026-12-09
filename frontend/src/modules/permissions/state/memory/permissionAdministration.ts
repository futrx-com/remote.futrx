import { PERMISSIONS_CHANGED_EVENT } from "@/modules/permissions/constants/rbac.ts";
import { PermissionAdministrationService } from "@/modules/permissions/state/memory/permissionAdministrationService.ts";
import { createPermissionAdministrationStore } from "@/modules/permissions/state/memory/permissionAdministrationStore.ts";

import { permissionsApi } from "@/modules/permissions/transport/http/permissions.ts";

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
