import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useReducer,
  useRef,
} from "react";
import { useLocation, useNavigate } from "react-router";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { WorkspaceUiState } from "@/modules/workspace/models/workspace.ts";
import type { ProjectSettingsTab, SettingsTab } from "@/core/models/routes.ts";
import { workspaceSidebarService } from "@/modules/workspace/services/workspaceSidebarService.ts";
import {
  chatPath,
  projectSettingsPath,
  resolveWorkspaceUrl,
  settingsPath,
} from "@/modules/workspace/services/workspaceNavigation.ts";
import { workspaceUiState } from "@/modules/workspace/services/workspaceUiState.ts";

/**
 * Derives the workspace UI from the address. The URL decides the view, chat,
 * settings tab and project; navigating means changing the URL, and the
 * `<Routes>` in router.web.tsx renders whatever it now describes.
 */
export function useWorkspaceNavigation(
  chats: ChatMeta[],
  loaded: boolean,
  enabled: boolean,
) {
  const location = useLocation();
  const url = location.pathname + location.search;
  // The router recreates `navigate` whenever the URL changes; reading it
  // through a ref keeps the navigation callbacks below stable.
  const routerNavigate = useNavigate();
  const navigateRef = useRef(routerNavigate);
  navigateRef.current = routerNavigate;

  const [overlays, dispatch] = useReducer(
    workspaceUiState.reduce,
    null,
    workspaceUiState.createInitial,
  );
  const { route } = useMemo(() => resolveWorkspaceUrl(url), [url]);

  // Settings pages sit over the last chat: "back" returns to it, and its
  // project stays active. Each settings area reopens on the tab it was last
  // left on.
  const lastChatId = useRef<string | null>(null);
  const lastSettingsTab = useRef<SettingsTab>("appearance");
  const lastProjectTab = useRef<ProjectSettingsTab>("info");
  if (route.view === "chat") lastChatId.current = route.chatId;
  if (route.view === "settings") lastSettingsTab.current = route.tab;
  if (route.view === "project-settings")
    lastProjectTab.current = route.projectTab;
  const activeChatId = lastChatId.current;
  const settingsTab = lastSettingsTab.current;
  const projectSettingsTab = lastProjectTab.current;

  const ui = useMemo<WorkspaceUiState>(
    () => ({
      view: route.view,
      activeChatId,
      settingsTab,
      settingsProjectId: route.projectId,
      projectSettingsTab,
      sidebarOpen: overlays.sidebarOpen,
      createProjectOpen: overlays.createProjectOpen,
    }),
    [
      route.view,
      route.projectId,
      activeChatId,
      settingsTab,
      projectSettingsTab,
      overlays,
    ],
  );

  const navigate = useCallback((path: string, replace = false) => {
    // The router writes history synchronously, so the address bar is current
    // even when several navigations happen before the next render.
    if (window.location.pathname === path && !window.location.search) return;
    void navigateRef.current(path, { replace });
  }, []);

  // Picks made from the mobile sidebar close it even when the address is
  // already the one picked.
  const selectChat = useCallback(
    (chatId: string | null) => {
      dispatch({ type: "close-sidebar" });
      navigate(chatPath(chatId));
    },
    [navigate],
  );
  const showChat = useCallback(
    () => navigate(chatPath(lastChatId.current)),
    [navigate],
  );
  const showSettings = useCallback(
    (tab: SettingsTab = lastSettingsTab.current) => {
      dispatch({ type: "close-sidebar" });
      navigate(settingsPath(tab));
    },
    [navigate],
  );
  const selectSettingsTab = useCallback(
    (tab: SettingsTab) => navigate(settingsPath(tab)),
    [navigate],
  );
  const showProjectSettings = useCallback(
    (projectId: string, tab: ProjectSettingsTab = lastProjectTab.current) => {
      dispatch({ type: "close-sidebar" });
      navigate(projectSettingsPath(projectId, tab));
    },
    [navigate],
  );
  const openSidebar = useCallback(() => dispatch({ type: "open-sidebar" }), []);
  const closeSidebar = useCallback(
    () => dispatch({ type: "close-sidebar" }),
    [],
  );
  const openCreateProject = useCallback(
    () => dispatch({ type: "open-create-project" }),
    [],
  );
  const closeCreateProject = useCallback(
    () => dispatch({ type: "close-create-project" }),
    [],
  );

  // Every address change, including back/forward, lands with the mobile
  // sidebar closed and legacy or non-canonical addresses rewritten in place.
  useLayoutEffect(() => {
    dispatch({ type: "close-sidebar" });
    const { canonicalUrl } = resolveWorkspaceUrl(url);
    if (canonicalUrl) void navigateRef.current(canonicalUrl, { replace: true });
  }, [url]);

  // "/" (or an unknown address) opens the newest chat once the list arrives.
  useEffect(() => {
    if (route.view !== "chat" || !loaded) return;
    const chatId = workspaceSidebarService.initialChatId(
      enabled,
      route.chatId,
      chats,
    );
    if (chatId) navigate(chatPath(chatId), true);
  }, [chats, loaded, enabled, route.chatId, route.view, navigate]);

  // Avoid painting an empty chat view between a deletion and its replacement.
  useLayoutEffect(() => {
    // Wait for the first snapshot before resolving a chat opened from a notification.
    if (!loaded || route.view !== "chat") return;
    if (workspaceSidebarService.isActiveChatMissing(chats, route.chatId)) {
      navigate(
        chatPath(workspaceSidebarService.replacementChatId(chats)),
        true,
      );
    }
  }, [chats, loaded, route.chatId, route.view, navigate]);

  return {
    ui,
    selectChat,
    openSidebar,
    closeSidebar,
    showChat,
    showSettings,
    selectSettingsTab,
    showProjectSettings,
    openCreateProject,
    closeCreateProject,
  };
}
