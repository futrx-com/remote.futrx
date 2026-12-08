import { useState } from "preact/hooks";
import { createPermissionAdministration } from "@/modules/permissions/services/permissions.ts";
import { useAuthContext } from "@/modules/auth/state/memory/AuthContext.tsx";
import { useWorkspaceContext } from "@/modules/workspace/state/memory/WorkspaceContext.tsx";
import { usePermissionAdministration } from "@/modules/permissions/hooks/usePermissionAdministration.ts";
import { PermissionsSettings } from "@/modules/permissions/ui/PermissionsSettings.tsx";
import { SettingsNotice } from "@/core/ui/SettingsNotice.tsx";

/** `/settings/permissions` */
export function PermissionsSettingsPage() {
  const { auth } = useAuthContext();
  const { projects } = useWorkspaceContext();
  const [administration] = useState(createPermissionAdministration);
  const permissions = usePermissionAdministration(auth.isAdmin, administration);

  if (!auth.isAdmin) {
    return <SettingsNotice>Permissions are managed by server administrators.</SettingsNotice>;
  }
  return <PermissionsSettings permissions={permissions} projects={projects} />;
}
