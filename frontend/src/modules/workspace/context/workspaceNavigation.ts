import type { ProjectSettingsTab, SettingsTab, WorkspaceView } from "@/modules/workspace/models/workspace.ts";

// Only workspace addresses are routed in-app; every other same-origin link
// (downloads, /auth/logout, API URLs) keeps its normal full-page navigation.
export const WORKSPACE_LINK_SCOPE =
  /^\/(?:$|[?#]|chats\/|settings(?:$|[/?#])|projects\/[^/?#]+\/settings(?:$|[/?#]))/;

export interface WorkspaceRoute {
  view: WorkspaceView;
  chatId: string | null;
  tab: SettingsTab;
  projectId: string | null;
  projectTab: ProjectSettingsTab;
}

const SETTINGS_TABS = new Set<SettingsTab>([
  "appearance", "notifications", "harnesses", "users", "security",
  "applications", "updates", "info", "usage", "permissions", "audit", "email",
]);

const PROJECT_SETTINGS_TABS = new Set<ProjectSettingsTab>([
  "info", "general", "secrets", "applications", "sharing",
]);

const CHAT_ID = /^[0-9a-f]{4,32}$/;

const DEFAULTS = { chatId: null, tab: "appearance", projectId: null, projectTab: "info" } as const;

function chatRoute(chatId: string | null): WorkspaceRoute {
  return { ...DEFAULTS, view: "chat", chatId };
}

/**
 * Reads the view an address describes. Anything unrecognised is the chat view
 * with no chat selected, which then opens the newest chat.
 */
export function parseWorkspaceRoute(pathname: string, search = ""): WorkspaceRoute {
  const legacyChat = new URLSearchParams(search).get("chat");
  if (legacyChat && CHAT_ID.test(legacyChat)) return chatRoute(legacyChat);
  const chat = /^\/chats\/([^/]+)\/?$/.exec(pathname);
  if (chat) return chatRoute(CHAT_ID.test(chat[1]) ? chat[1] : null);
  const settings = /^\/settings(?:\/([^/]+))?\/?$/.exec(pathname);
  if (settings) {
    const requested = (settings[1] === "agents" ? "harnesses" : settings[1]) as SettingsTab | undefined;
    return {
      ...DEFAULTS,
      view: "settings",
      tab: requested && SETTINGS_TABS.has(requested) ? requested : "appearance",
    };
  }
  const project = /^\/projects\/([^/]+)\/settings(?:\/([^/]+))?\/?$/.exec(pathname);
  if (project) {
    const requested = project[2] as ProjectSettingsTab | undefined;
    return {
      ...DEFAULTS,
      view: "project-settings",
      projectId: decodeURIComponent(project[1]),
      projectTab: requested && PROJECT_SETTINGS_TABS.has(requested) ? requested : "info",
    };
  }
  return chatRoute(null);
}

export function chatPath(chatId: string | null): string {
  return chatId ? `/chats/${encodeURIComponent(chatId)}` : "/";
}

export function settingsPath(tab: SettingsTab): string {
  return `/settings/${tab}`;
}

export function projectSettingsPath(projectId: string, tab: ProjectSettingsTab): string {
  return `/projects/${encodeURIComponent(projectId)}/settings/${tab}`;
}

export function workspaceRoutePath(route: WorkspaceRoute): string {
  if (route.view === "settings") return settingsPath(route.tab);
  if (route.view === "project-settings" && route.projectId) {
    return projectSettingsPath(route.projectId, route.projectTab);
  }
  return chatPath(route.chatId);
}

export interface ResolvedWorkspaceUrl {
  route: WorkspaceRoute;
  /** The address to replace the current one with, or null when it is already canonical. */
  canonicalUrl: string | null;
}

/**
 * Reads a router URL ("/path?query") and reports whether it needs
 * canonicalizing: legacy `?chat=` links, bare `/settings`, renamed or unknown
 * tabs, invalid chat ids and trailing slashes all redirect in place.
 */
export function resolveWorkspaceUrl(url: string): ResolvedWorkspaceUrl {
  const { pathname, search } = new URL(url, "http://workspace.invalid");
  const route = parseWorkspaceRoute(pathname, search);
  const canonicalPath = workspaceRoutePath(route);
  const routedPath = pathname.startsWith("/chats/") ||
    pathname === "/settings" ||
    pathname.startsWith("/settings/") ||
    route.view === "project-settings";
  const needsReplace = new URLSearchParams(search).has("chat") ||
    (routedPath && pathname !== canonicalPath);
  return { route, canonicalUrl: needsReplace ? canonicalPath : null };
}
