import { workspaceNavigationService } from "@/modules/workspace/services/web/workspaceNavigationService.web.ts";

const workspaceNavigation = { workspaceNavigationService };

export function useWorkspaceChatGroups() {
  return workspaceNavigation;
}
