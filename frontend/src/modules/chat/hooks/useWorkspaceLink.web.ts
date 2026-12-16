import { internalPathOpenUrl } from "@/modules/chat/services/workspaceLinkService.web.ts";
export type { WorkspaceLinkContext } from "@/modules/chat/services/workspaceLinkService.web.ts";

const workspaceLink = { internalPathOpenUrl };

export function useWorkspaceLink() {
  return workspaceLink;
}
