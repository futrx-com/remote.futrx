import { PermissionLookupContext } from "@/state/context/PermissionLookupContext.ts";
import { permissionLookup } from "@/app/permissions.ts";
import type { ComponentChildren } from "preact";
import { AuthProvider } from "@/state/context/AuthContext.tsx";
import { ConfirmProvider } from "@/app/containers/ConfirmProvider.tsx";
import { UserSettingsProvider } from "@/state/context/UserSettingsContext.tsx";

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
