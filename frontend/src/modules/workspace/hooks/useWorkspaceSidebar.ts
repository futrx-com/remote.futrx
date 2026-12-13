import { workspaceSidebarService } from "@/modules/workspace/services/workspaceSidebarService.ts";

const workspaceSidebar = { workspaceSidebarService };

export function useWorkspaceSidebar() {
  return workspaceSidebar;
}
