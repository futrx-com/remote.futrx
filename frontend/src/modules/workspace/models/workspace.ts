import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";

/** What the workspace feed has delivered so far. */
export interface WorkspaceSnapshot {
  chats: ChatMeta[];
  projects: ProjectMeta[];
  /** False until the first snapshot lands. An empty list before that means
   *  "not known yet", not "none" — callers must not act on the difference. */
  loaded: boolean;
}

/** Opens the workspace feed and reports messages until the returned call. */
export type SubscribeToWorkspace = (
  onMessage: (message: WorkspaceMessage) => void,
) => () => void;

export interface WorkspaceStoreState {
  snapshot: WorkspaceSnapshot;
}

export interface WorkspaceStoreActions {
  setConnected: (connected: boolean) => void;
  /** Applies a chat this client just created, ahead of the server's own
   *  `chat.upsert` for it. */
  seedChat: (chat: ChatMeta) => void;
}

export type WorkspaceView = "chat" | "settings" | "project-settings";

export type SettingsTab =
  | "appearance" | "notifications" | "harnesses" | "users" | "security"
  | "applications" | "updates" | "info" | "usage" | "permissions" | "audit" | "email";

export type ProjectSettingsTab = "info" | "general" | "secrets" | "applications" | "sharing";

export interface WorkspaceUiState {
  activeChatId: string | null;
  /** The project whose settings are open, when `view` is "project-settings". */
  settingsProjectId: string | null;
  projectSettingsTab: ProjectSettingsTab;
  sidebarOpen: boolean;
  createProjectOpen: boolean;
  view: WorkspaceView;
  settingsTab: SettingsTab;
}

/** UI state the address does not carry: overlays that open over any view. */
export interface WorkspaceOverlayState {
  sidebarOpen: boolean;
  createProjectOpen: boolean;
}

export type WorkspaceOverlayAction =
  | { type: "open-sidebar" }
  | { type: "close-sidebar" }
  | { type: "open-create-project" }
  | { type: "close-create-project" };

export type DropPosition = "before" | "after";

interface ProjectSidebarNode {
  project: ProjectMeta;
  chats: ChatMeta[];
}

/** The project tree. Ranked search results are owned by the search state. */
export interface WorkspaceSidebarModel {
  visibleProjects: ProjectSidebarNode[];
  visibleLooseChats: ChatMeta[];
  totalChats: number;
  totalProjects: number;
}

export type WorkspaceMessage =
  | { type: "workspace.snapshot"; chats: ChatMeta[]; projects: ProjectMeta[] }
  | { type: "chat.upsert"; chat: ChatMeta }
  | { type: "chat.delete"; id: string }
  | { type: "project.upsert"; project: ProjectMeta }
  | { type: "project.delete"; id: string };
