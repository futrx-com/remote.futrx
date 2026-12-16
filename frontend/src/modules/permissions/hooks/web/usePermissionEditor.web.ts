import { permissionErrors } from "@/core/errors/web/permissionErrors.web.ts";
import { permissionBranchService } from "@/modules/permissions/services/web/permissionBranchService.web.ts";
import { permissionFormService } from "@/modules/permissions/services/web/permissionFormService.web.ts";

/** UI gateway to permission validation, role rules, and server error mapping. */
export function usePermissionEditor() {
  return {
    forms: permissionFormService,
    branches: permissionBranchService,
    errors: permissionErrors,
  };
}
