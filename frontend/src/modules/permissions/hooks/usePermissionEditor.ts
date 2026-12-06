import { permissionErrors } from "@/core/transport/http/permissionErrors.ts";
import { permissionBranchService } from "@/modules/permissions/services/permissionBranchService.ts";
import { permissionFormService } from "@/modules/permissions/services/permissionFormService.ts";

/** UI gateway to permission validation, role rules, and server error mapping. */
export function usePermissionEditor() {
  return {
    forms: permissionFormService,
    branches: permissionBranchService,
    errors: permissionErrors,
  };
}
