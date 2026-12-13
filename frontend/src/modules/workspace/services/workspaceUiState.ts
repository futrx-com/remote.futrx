import type {
  WorkspaceOverlayAction,
  WorkspaceOverlayState,
} from "@/modules/workspace/models/workspace.ts";

// Which view is showing, and which chat or settings tab, comes from the
// address (see useWorkspaceNavigation); only the overlays live here.
class WorkspaceOverlayTransitions {
  createInitial(): WorkspaceOverlayState {
    return { sidebarOpen: false, createProjectOpen: false };
  }

  readonly reduce = (
    state: WorkspaceOverlayState,
    action: WorkspaceOverlayAction,
  ): WorkspaceOverlayState => {
    switch (action.type) {
      case "open-sidebar":
        return state.sidebarOpen ? state : { ...state, sidebarOpen: true };
      case "close-sidebar":
        return state.sidebarOpen ? { ...state, sidebarOpen: false } : state;
      case "open-create-project":
        return { ...state, createProjectOpen: true };
      case "close-create-project":
        return { ...state, createProjectOpen: false };
    }
  };
}

export const workspaceUiState = new WorkspaceOverlayTransitions();
