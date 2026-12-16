import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/web/useWorkspaceContext.web.ts";
import { usePermissionAdministration } from "@/modules/permissions/hooks/web/usePermissionAdministration.web.ts";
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
