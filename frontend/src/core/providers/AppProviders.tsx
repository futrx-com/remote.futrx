import { PermissionLookupContext } from "@/modules/permissions/state/memory/PermissionLookupContext.ts";
import { permissionLookup } from "@/modules/permissions/services/permissions.ts";
import type { ComponentChildren } from "preact";
import { AuthProvider } from "@/modules/auth/state/memory/AuthProvider.tsx";
import { ConfirmProvider } from "@/core/state/memory/ConfirmProvider.tsx";
import { UserSettingsProvider } from "@/modules/settings/state/memory/UserSettingsContext.tsx";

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
