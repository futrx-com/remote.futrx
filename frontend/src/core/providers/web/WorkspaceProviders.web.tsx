import { MarketplaceProvider } from "@/modules/applications/state/memory/web/MarketplaceContext.web.tsx";
import type { ComponentChildren } from "preact";
import { WorkspaceProvider } from "@/modules/workspace/state/memory/web/WorkspaceContext.web.tsx";
import { useExtensions } from "@/modules/applications/hooks/web/useExtensions.web.ts";
import { WorkspaceSearchContext } from "@/modules/workspace/state/memory/web/WorkspaceSearchContext.web.ts";
import { workspaceSearchSurfaces } from "@/modules/workspace/state/memory/web/workspaceSearch.web.ts";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useSelfUpdate } from "@/modules/server/hooks/web/useSelfUpdate.web.ts";
import { SelfUpdateContext } from "@/modules/server/state/memory/web/SelfUpdateContext.web.ts";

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
