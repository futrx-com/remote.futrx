import { useState } from "preact/hooks";
import { createPermissionAdministration } from "@/modules/permissions/services/permissions.ts";
import { PLATFORM_SCOPE } from "@/modules/users/constants/user-roles.ts";
import { useAuthContext } from "@/modules/auth/state/memory/AuthContext.tsx";
import { usePermissionAdministration } from "@/modules/permissions/hooks/usePermissionAdministration.ts";
import { useUserDirectory } from "@/modules/users/hooks/useUserDirectory.ts";
import { UsersPanel } from "@/modules/users/ui/UsersPanel.tsx";
import { GoogleOAuthSettings } from "@/modules/auth/ui/GoogleOAuthSettings.tsx";

/** `/settings/users` */
export function UsersSettingsPage() {
  const { auth } = useAuthContext();
  const userDirectory = useUserDirectory(auth.isAdmin);
  const [administration] = useState(createPermissionAdministration);
  const permissions = usePermissionAdministration(auth.isAdmin, administration);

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
          permissions.removeBinding({ roleId, userEmail, scope: PLATFORM_SCOPE })
        }
      />
    </div>
  );
}
