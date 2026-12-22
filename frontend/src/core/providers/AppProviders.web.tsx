import { PermissionLookupContext } from "@/modules/permissions/state/PermissionLookupContext.ts";
import { permissionLookup } from "@/modules/permissions/services/permissions.ts";
import { type ReactNode } from "react";
import { AuthProvider } from "@/modules/auth/state/AuthProvider.tsx";
import { ConfirmDialog } from "@/core/ui/web/ConfirmDialog.tsx";
import { ConfirmProvider } from "@/core/state/memory/ConfirmProvider.tsx";
import { UserSettingsProvider } from "@/modules/settings/state/UserSettingsContext.tsx";

export function AppProviders({ children }: { children: ReactNode }) {
  return (
    <AuthProvider>
      <UserSettingsProvider>
        <ConfirmProvider Dialog={ConfirmDialog}>
          <PermissionLookupContext.Provider value={permissionLookup}>
            {children}
          </PermissionLookupContext.Provider>
        </ConfirmProvider>
      </UserSettingsProvider>
    </AuthProvider>
  );
}
