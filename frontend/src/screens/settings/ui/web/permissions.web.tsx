import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import { usePermissionAdministration } from "@/modules/permissions/hooks/usePermissionAdministration.ts";
import { PermissionsSettings } from "@/modules/permissions/ui/web/PermissionsSettings.web.tsx";
import { SettingsNotice } from "@/core/ui/web/SettingsNotice.web.tsx";

/** `/settings/permissions` */
export function PermissionsSettingsPage() {
  const { auth } = useAuthContext();
  const { projects } = useWorkspaceContext();
  const permissions = usePermissionAdministration(auth.isAdmin);

  if (!auth.isAdmin) {
    return (
      <SettingsNotice>
        Permissions are managed by server administrators.
      </SettingsNotice>
    );
  }
  return <PermissionsSettings permissions={permissions} projects={projects} />;
}
