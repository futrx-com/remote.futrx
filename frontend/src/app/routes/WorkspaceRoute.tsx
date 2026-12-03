import { WorkspaceProvider } from "@/state/context/WorkspaceContext.tsx";
import { useExtensions } from "@/app/extensions/useExtensions.ts";
import { WorkspaceContainer } from "@/app/containers/WorkspaceContainer.tsx";
import { WorkspaceSearchContext } from "@/state/context/WorkspaceSearchContext.ts";
import { workspaceSearchSurfaces } from "@/app/workspaceSearch.ts";

export function WorkspaceRoute({ enabled }: { enabled: boolean }) {
  useExtensions(enabled);

  return (
    <WorkspaceProvider enabled={enabled}>
      <WorkspaceSearchContext.Provider value={workspaceSearchSurfaces}>
        <WorkspaceContainer />
      </WorkspaceSearchContext.Provider>
    </WorkspaceProvider>
  );
}
