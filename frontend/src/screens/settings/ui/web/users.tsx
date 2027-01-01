import { PLATFORM_SCOPE } from "@/modules/users/constants/user-roles.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { usePermissionAdministration } from "@/modules/permissions/hooks/usePermissionAdministration.ts";
import {
  saveOwnDisplayName,
  useDisplayName,
} from "@/modules/users/hooks/useDisplayName.ts";
import { useUserDirectory } from "@/modules/users/hooks/useUserDirectory.ts";
import { DisplayNameSettings } from "@/modules/users/ui/web/DisplayNameSettings.tsx";
import { UsersPanel } from "@/modules/users/ui/web/UsersPanel.tsx";
import { GoogleOAuthSettings } from "@/modules/auth/ui/web/GoogleOAuthSettings.tsx";

/** `/settings/users` */
export function UsersSettingsPage() {
  const { auth } = useAuthContext();
  const userDirectory = useUserDirectory(auth.isAdmin);
  const displayName = useDisplayName(auth.email);
  const permissions = usePermissionAdministration(auth.isAdmin);

  return (
    <div className="space-y-4">
      <DisplayNameSettings
        email={auth.email}
        current={displayName}
        onSave={(name) => saveOwnDisplayName(auth.email, name)}
      />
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
