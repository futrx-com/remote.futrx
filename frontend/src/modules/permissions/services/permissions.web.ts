import { PermissionLookupService } from "@/modules/permissions/services/permissionLookupService.web.ts";
import {
  effectivePermissionsApi,
  permissionsApi,
} from "@/modules/permissions/transport/permissions.web.ts";

export const permissionLookup = new PermissionLookupService({
  effective: effectivePermissionsApi.effective,
  listAccountTargets: permissionsApi.listAccountTargets,
});
