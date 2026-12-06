import type { ComponentChildren } from "preact";
import { WorkspaceProvider } from "@/modules/workspace/state/WorkspaceContext.tsx";
import { useExtensions } from "@/modules/extensions/hooks/useExtensions.ts";
import { WorkspaceContainer } from "@/app/layouts/workspace/WorkspaceContainer.tsx";
import { WorkspaceSearchContext } from "@/modules/workspace/state/WorkspaceSearchContext.ts";
import { workspaceSearchSurfaces } from "@/modules/workspace/services/workspaceSearch.ts";

/** The signed-in workspace shell; `children` is the page router from App.tsx. */
export function WorkspaceRoute({ enabled, children }: { enabled: boolean; children: ComponentChildren }) {
  useExtensions(enabled);

  return (
    <WorkspaceProvider enabled={enabled}>
      <WorkspaceSearchContext.Provider value={workspaceSearchSurfaces}>
        <WorkspaceContainer>{children}</WorkspaceContainer>
      </WorkspaceSearchContext.Provider>
    </WorkspaceProvider>
  );
}
