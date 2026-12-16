import { workspaceNavigationService } from "@/modules/workspace/services/workspaceNavigationService.web.ts";

const workspaceNavigation = { workspaceNavigationService };

export function useWorkspaceChatGroups() {
  return workspaceNavigation;
}
