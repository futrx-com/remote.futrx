import { workspaceSidebarService } from "@/modules/workspace/services/web/workspaceSidebarService.web.ts";

const workspaceSidebar = { workspaceSidebarService };

export function useWorkspaceSidebar() {
  return workspaceSidebar;
}
