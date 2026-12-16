import { permissionsViewState } from "@/modules/permissions/services/web/permissionsView.web.ts";

const permissionsView = { permissionsViewState };

export function usePermissionsView() {
  return permissionsView;
}
