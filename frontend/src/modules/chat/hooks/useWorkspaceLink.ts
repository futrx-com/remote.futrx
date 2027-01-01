import {
  internalPathOpenUrl,
  isSandboxLink,
} from "@/modules/chat/services/workspaceLinkService.ts";
export type { WorkspaceLinkContext } from "@/modules/chat/services/workspaceLinkService.ts";

const workspaceLink = { internalPathOpenUrl, isSandboxLink };

export function useWorkspaceLink() {
  return workspaceLink;
}
