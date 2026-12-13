import { internalPathOpenUrl } from "@/modules/chat/services/workspaceLinkService.ts";
export type { WorkspaceLinkContext } from "@/modules/chat/services/workspaceLinkService.ts";

const workspaceLink = { internalPathOpenUrl };

export function useWorkspaceLink() {
  return workspaceLink;
}
