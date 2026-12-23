import { useState } from "react";
import { useWorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";
import { searchPreferenceService } from "@/modules/workspace/state/searchPreferenceService";
import { createWorkspaceSearchSurface } from "@/modules/workspace/state/workspaceSearch";

export function useNativeSidebarSearch({
  chats,
  projects,
  loaded,
}: WorkspaceState) {
  const [surface] = useState(() =>
    createWorkspaceSearchSurface(searchPreferenceService),
  );
  return useWorkspaceSearch(surface, chats, projects, loaded, false);
}
