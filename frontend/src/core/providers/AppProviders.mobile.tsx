import { MarketplaceProvider } from "@/modules/applications/state/MarketplaceContext";
import { ConfirmDialog } from "@/core/ui/mobile/ConfirmDialog.tsx";
import { ConfirmProvider } from "@/core/state/memory/ConfirmProvider.tsx";
import type { ReactNode } from "react";
import { PermissionLookupContext } from "@/modules/permissions/state/PermissionLookupContext";
import { permissionLookup } from "@/modules/permissions/services/permissions";
import { SessionAuthProvider } from "@/modules/auth/state/SessionAuthProvider.mobile.tsx";
import { UserSettingsContext } from "@/modules/settings/state/userSettingsValue.ts";
import type { UserSettingsContextValue } from "@/modules/settings/models/userSettingsContext.ts";

export function AppProviders({
  children,
  session,
  userSettings,
}: {
  children: ReactNode;
  session: { email: string; isAdmin: boolean } | undefined;
  userSettings: UserSettingsContextValue;
}) {
  return (
    <SessionAuthProvider session={session}>
      <UserSettingsContext.Provider value={userSettings}>
        <PermissionLookupContext.Provider value={permissionLookup}>
          <MarketplaceProvider enabled={session?.isAdmin === true}>
            <ConfirmProvider Dialog={ConfirmDialog}>{children}</ConfirmProvider>
          </MarketplaceProvider>
        </PermissionLookupContext.Provider>
      </UserSettingsContext.Provider>
    </SessionAuthProvider>
  );
}
