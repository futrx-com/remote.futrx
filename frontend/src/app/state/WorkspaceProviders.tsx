import type { ComponentChildren } from "preact";
import { WorkspaceProvider } from "@/modules/workspace/state/memory/WorkspaceContext.tsx";
import { useExtensions } from "@/modules/extensions/hooks/useExtensions.ts";
import { WorkspaceSearchContext } from "@/modules/workspace/state/memory/WorkspaceSearchContext.ts";
import { workspaceSearchSurfaces } from "@/modules/workspace/services/workspaceSearch.ts";

/** State every signed-in workspace screen needs. */
export function WorkspaceProviders({ enabled, children }: { enabled: boolean; children: ComponentChildren }) {
  useExtensions(enabled);

  return (
    <WorkspaceProvider enabled={enabled}>
      <WorkspaceSearchContext.Provider value={workspaceSearchSurfaces}>
        {children}
      </WorkspaceSearchContext.Provider>
    </WorkspaceProvider>
  );
}
