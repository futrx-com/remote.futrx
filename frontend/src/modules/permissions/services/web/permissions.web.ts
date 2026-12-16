import { PermissionLookupService } from "@/modules/permissions/services/web/permissionLookupService.web.ts";
import {
  effectivePermissionsApi,
  permissionsApi,
} from "@/modules/permissions/transport/http/web/permissions.web.ts";

export const permissionLookup = new PermissionLookupService({
  effective: effectivePermissionsApi.effective,
  listAccountTargets: permissionsApi.listAccountTargets,
});
