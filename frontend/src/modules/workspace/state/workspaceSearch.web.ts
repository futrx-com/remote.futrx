import type { SearchPreferences } from "@/modules/workspace/models/workspaceSearch.web.ts";
import {
  ephemeralSearchPreferenceService,
  searchPreferenceService,
} from "@/modules/workspace/state/searchPreferenceService.web.ts";
import { SearchSelectionService } from "@/modules/workspace/state/searchSelectionService.web.ts";
import type {
  WorkspaceSearchSurface,
  WorkspaceSearchSurfaces,
} from "@/modules/workspace/state/WorkspaceSearchContext.web.ts";
import { createWorkspaceSearchStore } from "@/modules/workspace/state/workspaceSearchStore.web.ts";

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
