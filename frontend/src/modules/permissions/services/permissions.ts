import { PermissionLookupService } from "@/modules/permissions/services/permissionLookupService.ts";
import {
  effectivePermissionsApi,
  permissionsApi,
} from "@/modules/permissions/transport/permissions.ts";

export const permissionLookup = new PermissionLookupService({
  effective: effectivePermissionsApi.effective,
  listAccountTargets: permissionsApi.listAccountTargets,
});
