import type { WorkspaceSnapshot } from "@/modules/workspace/models/workspace.ts";

/** Default host workspace used when a chat has no current directory. */
export const DEFAULT_WORKSPACE_PATH = "/opt/remote.futrx";

export const EMPTY_WORKSPACE_SNAPSHOT: WorkspaceSnapshot = {
  chats: [],
  projects: [],
  loaded: false,
};

/** Project badge hues: blue, teal, green, olive, amber, terracotta, rose, violet. */
export const PROJECT_HUES = [214, 180, 145, 90, 40, 18, 340, 262] as const;
