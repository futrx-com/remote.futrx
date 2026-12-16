import { permissionsViewState } from "@/modules/permissions/services/permissionsView.web.ts";

const permissionsView = { permissionsViewState };

export function usePermissionsView() {
  return permissionsView;
}
