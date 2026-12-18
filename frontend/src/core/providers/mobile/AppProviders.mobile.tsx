import { MarketplaceProvider } from "@/modules/applications/state/MarketplaceContext";
import type { ReactNode } from "react";
import { PermissionLookupContext } from "@/modules/permissions/state/PermissionLookupContext";
import { permissionLookup } from "@/modules/permissions/services/permissions";

export function AppProviders({
  children,
  admin,
}: {
  children: ReactNode;
  admin: boolean;
}) {
  return (
    <PermissionLookupContext.Provider value={permissionLookup}>
      <MarketplaceProvider enabled={admin}>{children}</MarketplaceProvider>
    </PermissionLookupContext.Provider>
  );
}
