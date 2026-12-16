import { PERMISSIONS_CHANGED_EVENT } from "@/modules/permissions/constants/rbac.web.ts";
import { PermissionAdministrationService } from "@/modules/permissions/state/permissionAdministrationService.web.ts";
import { createPermissionAdministrationStore } from "@/modules/permissions/state/permissionAdministrationStore.web.ts";

import { permissionsApi } from "@/modules/permissions/transport/permissions.web.ts";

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
