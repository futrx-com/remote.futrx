import { workspaceSidebarService } from "@/modules/workspace/services/workspaceSidebarService.web.ts";

const workspaceSidebar = { workspaceSidebarService };

export function useWorkspaceSidebar() {
  return workspaceSidebar;
}
