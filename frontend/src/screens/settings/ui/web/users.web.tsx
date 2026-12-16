import { PLATFORM_SCOPE } from "@/modules/users/constants/web/user-roles.web.ts";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { usePermissionAdministration } from "@/modules/permissions/hooks/web/usePermissionAdministration.web.ts";
import { useUserDirectory } from "@/modules/users/hooks/web/useUserDirectory.web.ts";
import { UsersPanel } from "@/modules/users/ui/web/UsersPanel.web.tsx";
import { GoogleOAuthSettings } from "@/modules/auth/ui/web/GoogleOAuthSettings.web.tsx";

/** `/settings/users` */
export function UsersSettingsPage() {
  const { auth } = useAuthContext();
  const userDirectory = useUserDirectory(auth.isAdmin);
  const permissions = usePermissionAdministration(auth.isAdmin);

  return (
    <div class="space-y-4">
      {auth.isAdmin && <GoogleOAuthSettings />}
      <UsersPanel
        currentEmail={auth.email}
        isAdmin={auth.isAdmin}
        users={userDirectory.users}
        loading={userDirectory.loading}
        error={userDirectory.error}
        canAddUsers={auth.googleOAuthEnabled}
        onAdd={userDirectory.add}
        onRemove={userDirectory.remove}
        onSetRole={userDirectory.setRole}
        customRoles={permissions.roles}
        bindings={permissions.bindings}
        onBindRole={(userEmail, roleId) =>
          permissions.addBinding({ roleId, userEmail, scope: PLATFORM_SCOPE })
        }
        onUnbindRole={(userEmail, roleId) =>
          permissions.removeBinding({
            roleId,
            userEmail,
            scope: PLATFORM_SCOPE,
          })
        }
      />
    </div>
  );
}
