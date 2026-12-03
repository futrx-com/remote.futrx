import { permissionErrors } from "@/api/permissionErrors.ts";
import { permissionBranchService } from "@/services/permissions/permissionBranchService.ts";
import { permissionFormService } from "@/services/permissions/permissionFormService.ts";

/** UI gateway to permission validation, role rules, and server error mapping. */
export function usePermissionEditor() {
  return {
    forms: permissionFormService,
    branches: permissionBranchService,
    errors: permissionErrors,
  };
}
