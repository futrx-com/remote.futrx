import { MarketplaceProvider } from "@/modules/applications/state/memory/MarketplaceContext.tsx";
import type { ComponentChildren } from "preact";
import { WorkspaceProvider } from "@/modules/workspace/state/memory/WorkspaceContext.tsx";
import { useExtensions } from "@/modules/applications/hooks/useExtensions.ts";
import { WorkspaceSearchContext } from "@/modules/workspace/state/memory/WorkspaceSearchContext.ts";
import { workspaceSearchSurfaces } from "@/modules/workspace/state/memory/workspaceSearch.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useSelfUpdate } from "@/modules/server/hooks/useSelfUpdate.ts";
import { SelfUpdateContext } from "@/modules/server/state/memory/SelfUpdateContext.ts";

/** State every signed-in workspace screen needs. */
export function WorkspaceProviders({
  enabled,
  children,
}: {
  enabled: boolean;
  children: ComponentChildren;
}) {
  useExtensions(enabled);
  const { auth } = useAuthContext();
  // Admins see available updates in the sidebar and under Settings → Updates.
  const selfUpdate = useSelfUpdate(auth.authenticated && auth.isAdmin);

  return (
    <WorkspaceProvider enabled={enabled}>
      <WorkspaceSearchContext.Provider value={workspaceSearchSurfaces}>
        <SelfUpdateContext.Provider value={selfUpdate}>
          <MarketplaceProvider enabled={auth.authenticated && auth.isAdmin}>
            {children}
          </MarketplaceProvider>
        </SelfUpdateContext.Provider>
      </WorkspaceSearchContext.Provider>
    </WorkspaceProvider>
  );
}
