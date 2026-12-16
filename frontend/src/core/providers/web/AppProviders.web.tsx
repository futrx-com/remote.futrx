import { PermissionLookupContext } from "@/modules/permissions/state/PermissionLookupContext.web.ts";
import { permissionLookup } from "@/modules/permissions/services/permissions.web.ts";
import type { ComponentChildren } from "preact";
import { AuthProvider } from "@/modules/auth/state/AuthProvider.web.tsx";
import { ConfirmProvider } from "@/core/state/memory/web/ConfirmProvider.web.tsx";
import { UserSettingsProvider } from "@/modules/settings/state/UserSettingsContext.web.tsx";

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
