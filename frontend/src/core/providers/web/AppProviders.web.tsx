import { PermissionLookupContext } from "@/modules/permissions/state/memory/web/PermissionLookupContext.web.ts";
import { permissionLookup } from "@/modules/permissions/services/web/permissions.web.ts";
import type { ComponentChildren } from "preact";
import { AuthProvider } from "@/modules/auth/state/memory/web/AuthProvider.web.tsx";
import { ConfirmProvider } from "@/core/state/memory/web/ConfirmProvider.web.tsx";
import { UserSettingsProvider } from "@/modules/settings/state/memory/web/UserSettingsContext.web.tsx";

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
