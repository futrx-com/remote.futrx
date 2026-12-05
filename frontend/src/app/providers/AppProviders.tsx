import { PermissionLookupContext } from "@/core/rbac/PermissionLookupContext.ts";
import { permissionLookup } from "@/modules/permissions/services/permissions.ts";
import type { ComponentChildren } from "preact";
import { AuthProvider } from "@/modules/auth/context/AuthContext.tsx";
import { ConfirmProvider } from "@/app/providers/ConfirmProvider.tsx";
import { UserSettingsProvider } from "@/modules/settings/context/UserSettingsContext.tsx";

export function AppProviders({ children }: { children: ComponentChildren }) {
  return (
    <AuthProvider>
      <UserSettingsProvider>
        <ConfirmProvider>
          <PermissionLookupContext.Provider value={permissionLookup}>
            {children}
          </PermissionLookupContext.Provider>
        </ConfirmProvider>
      </UserSettingsProvider>
    </AuthProvider>
  );
}
