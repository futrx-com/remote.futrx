import type { SearchPreferences } from "@/modules/workspace/models/workspaceSearch.ts";
import {
  ephemeralSearchPreferenceService,
  searchPreferenceService,
} from "@/modules/workspace/state/persistent/searchPreferenceService.ts";
import { SearchSelectionService } from "@/modules/workspace/state/memory/searchSelectionService.ts";
import type {
  WorkspaceSearchSurface,
  WorkspaceSearchSurfaces,
} from "@/modules/workspace/state/memory/WorkspaceSearchContext.ts";
import { createWorkspaceSearchStore } from "@/modules/workspace/state/memory/workspaceSearchStore.ts";

export function createWorkspaceSearchSurface(
  preferences: SearchPreferences,
): WorkspaceSearchSurface {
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
