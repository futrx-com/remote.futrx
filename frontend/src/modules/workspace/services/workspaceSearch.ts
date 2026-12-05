import type { SearchPreferences } from "@/modules/workspace/ports/workspaceSearch.ts";
import {
  ephemeralSearchPreferenceService,
  searchPreferenceService,
} from "@/modules/workspace/services/searchPreferenceService.ts";
import { SearchSelectionService } from "@/modules/workspace/services/searchSelectionService.ts";
import type { WorkspaceSearchSurface, WorkspaceSearchSurfaces } from "@/modules/workspace/context/WorkspaceSearchContext.ts";
import { createWorkspaceSearchStore } from "@/modules/workspace/stores/workspaceSearchStore.ts";

export function createWorkspaceSearchSurface(preferences: SearchPreferences): WorkspaceSearchSurface {
  const store = createWorkspaceSearchStore({
    filters: preferences.readFilters(),
    sort: preferences.readSort(),
  });
  return { store, selection: new SearchSelectionService(store, preferences) };
}

// Preserve page lifetime: dismissing or unmounting a surface keeps its input.
// Only the sidebar reads and writes durable preferences.
export const workspaceSearchSurfaces: WorkspaceSearchSurfaces = {
  sidebar: createWorkspaceSearchSurface(searchPreferenceService),
  palette: createWorkspaceSearchSurface(ephemeralSearchPreferenceService),
};
