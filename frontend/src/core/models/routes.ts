import type { ComponentType } from "preact";

/** A lazily loaded page, as returned by preact-iso's `lazy()`. */
export type LazyPage = ComponentType & { preload: () => Promise<unknown> };

/** A page mounted directly in the workspace, such as `/chats/*`. */
export interface WorkspaceRoute {
  path: string;
  page: LazyPage;
  /** Shown for any URL no other route matches. */
  fallback?: boolean;
}

/** A tab in a settings screen: its page plus what the tab bar shows. */
export interface SettingsTabRoute<Id extends string = string> {
  id: Id;
  label: string;
  description: string;
  Icon: ComponentType<{ class?: string }>;
  page: LazyPage;
  /** Position in the tab bar; tabs from every module are sorted by it. */
  order: number;
  /** Hidden from non-admins instead of showing a notice. */
  adminOnly?: boolean;
}

/**
 * Everything a module mounts in the app. Each module exports one from its
 * `router.tsx`; `app/router.tsx` combines them.
 */
export interface ModuleRouter<
  SettingsId extends string = string,
  ProjectSettingsId extends string = string,
> {
  workspace?: WorkspaceRoute[];
  settings?: SettingsTabRoute<SettingsId>[];
  projectSettings?: SettingsTabRoute<ProjectSettingsId>[];
}

export type WorkspaceView = "chat" | "settings" | "project-settings";

export type SettingsTab =
  | "appearance"
  | "notifications"
  | "harnesses"
  | "users"
  | "security"
  | "applications"
  | "updates"
  | "info"
  | "usage"
  | "permissions"
  | "audit"
  | "email";

export type ProjectSettingsTab =
  "info" | "general" | "secrets" | "applications" | "sharing";
