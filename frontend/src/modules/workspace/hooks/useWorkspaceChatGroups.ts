import { workspaceNavigationService } from "@/modules/workspace/services/workspaceNavigationService.ts";

const workspaceNavigation = { workspaceNavigationService };

export function useWorkspaceChatGroups() {
  return workspaceNavigation;
}
