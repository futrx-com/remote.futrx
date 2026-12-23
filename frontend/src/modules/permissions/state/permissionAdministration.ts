import { permissionChanges } from "@/modules/permissions/state/permissionChanges.ts";
import { PermissionAdministrationService } from "@/modules/permissions/state/permissionAdministrationService.ts";
import { createPermissionAdministrationStore } from "@/modules/permissions/state/permissionAdministrationStore.ts";

import { permissionsApi } from "@/modules/permissions/transport/permissions.ts";

/** Constructed once per settings page mount, preserving the original hook lifetime. */
export function createPermissionAdministration() {
  const store = createPermissionAdministrationStore();
  const commands = new PermissionAdministrationService(
    permissionsApi,
    store,
    permissionChanges.announce,
  );
  return { store, commands };
}
