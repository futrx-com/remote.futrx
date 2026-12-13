import { permissionsViewState } from "@/modules/permissions/services/permissionsView.ts";

const permissionsView = { permissionsViewState };

export function usePermissionsView() {
  return permissionsView;
}
