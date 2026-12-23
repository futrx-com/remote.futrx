import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { usePermissionAdministration } from "@/modules/permissions/hooks/usePermissionAdministration.ts";
import { PermissionsSettings } from "@/modules/permissions/ui/mobile/PermissionsSettings.tsx";
import { SettingsNotice } from "@/core/ui/mobile/SettingsNotice.tsx";

/** The Permissions settings page. Projects come from the workspace, which native has no context for. */
export function PermissionsSettingsPage({
  projects,
}: {
  projects: ProjectMeta[];
}) {
  const { auth } = useAuthContext();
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
