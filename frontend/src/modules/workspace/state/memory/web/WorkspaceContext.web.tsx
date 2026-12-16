import type { ComponentChildren } from "preact";
import { createContext } from "preact";
import { useCallback, useEffect, useMemo } from "preact/hooks";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { chatApi } from "@/modules/chat/transport/http/web/chatApi.web.ts";
import { createChatInput } from "@/modules/chat/services/createChatInput.ts";
import { projectApi } from "@/modules/projects/transport/http/web/projectApi.web.ts";
import { useWorkspaceData } from "@/modules/workspace/hooks/useWorkspaceData.ts";
import { useWorkspacePushLifecycle } from "@/modules/notifications/hooks/web/useWorkspacePushLifecycle.web.ts";
import { useWorkspaceTitle } from "@/modules/workspace/hooks/web/useWorkspaceTitle.web.ts";
import { useWorkspaceNavigation } from "@/modules/workspace/hooks/web/useWorkspaceNavigation.web.ts";
import { useUserSettingsContext } from "@/modules/settings/hooks/web/useUserSettingsContext.web.ts";
import type { WorkspaceUiState } from "@/modules/workspace/models/workspace.ts";
import type { ProjectSettingsTab, SettingsTab } from "@/core/models/routes.ts";
import { workspaceSidebarService } from "@/modules/workspace/services/web/workspaceSidebarService.web.ts";
import { harnessCapabilityCatalogStore } from "@/core/state/memory/web/harnessCapabilityCatalogStore.web.ts";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";

export interface WorkspaceContextValue {
  chats: ChatMeta[];
  projects: ProjectMeta[];
  activeChat: ChatMeta | null;
  /** False until the first workspace snapshot lands. An empty list before that
   *  means "not known yet" — surfaces must show placeholders, not empty states. */
  loaded: boolean;
  ui: WorkspaceUiState;
  selectChat: (chatId: string | null) => void;
  openSidebar: () => void;
  closeSidebar: () => void;
  showChat: () => void;
  showSettings: (tab?: SettingsTab) => void;
  selectSettingsTab: (tab: SettingsTab) => void;
  showProjectSettings: (projectId: string, tab?: ProjectSettingsTab) => void;
  openCreateProject: () => void;
  closeCreateProject: () => void;
  createProject: (name: string) => Promise<ProjectMeta>;
  createChat: (projectId?: string) => Promise<ChatMeta>;
  deleteChat: (chatId: string) => Promise<void>;
  forkChat: (chatId: string) => Promise<ChatMeta>;
  renameChat: (chatId: string, title: string) => Promise<void>;
  deleteProject: (projectId: string) => Promise<void>;
  reorderProjects: (projectIds: string[]) => Promise<void>;
}

export const WorkspaceContext = createContext<WorkspaceContextValue | null>(
  null,
);

export function WorkspaceProvider({
  enabled,
  children,
}: {
  enabled: boolean;
  children: ComponentChildren;
}) {
  ////////////////
  // Local State
  ////////////////
  const data = useWorkspaceData(enabled);
  const { auth, agentAuth } = useAuthContext();
  const { settings } = useUserSettingsContext();
  const {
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
  } = useWorkspaceNavigation(data.chats, data.loaded, enabled);
  const activeChat = workspaceSidebarService.activeChat(
    data.chats,
    ui.activeChatId,
  );
  const account = auth.email || auth.adminEmail;
  const capabilityUserId = account || "anonymous";
  const activeCapabilityProjectId = activeChat?.projectId;

  ////////////////
  // Handlers
  ////////////////
  const activateNewChat = useCallback(
    (chat: ChatMeta): ChatMeta => {
      data.seedChat(chat);
      selectChat(chat.id);
      return chat;
    },
    [data.seedChat, selectChat],
  );

  const createProject = useCallback(
    async (name: string): Promise<ProjectMeta> => {
      const project = await projectApi.create(name);
      return project;
    },
    [],
  );

  const createChat = useCallback(
    async (projectId?: string): Promise<ChatMeta> => {
      const chat = await chatApi.create(
        createChatInput(settings, projectId, agentAuth.providers),
      );
      return activateNewChat(chat);
    },
    [settings, agentAuth.providers, activateNewChat],
  );

  const deleteChat = useCallback(async (chatId: string) => {
    await chatApi.delete(chatId);
  }, []);

  const forkChat = useCallback(
    async (chatId: string): Promise<ChatMeta> => {
      const chat = await chatApi.fork(chatId);
      return activateNewChat(chat);
    },
    [activateNewChat],
  );

  const renameChat = useCallback(
    async (chatId: string, title: string) => {
      // The server pushes the renamed chat to every open sidebar; seeding the
      // response too means this one shows the new title without waiting for it.
      data.seedChat(await chatApi.update(chatId, { title }));
    },
    [data.seedChat],
  );

  const deleteProject = useCallback(
    async (projectId: string) => {
      await projectApi.delete(projectId);
      harnessCapabilityCatalogStore
        .getState()
        .removeProject(capabilityUserId, projectId);
    },
    [capabilityUserId],
  );

  const reorderProjects = useCallback(async (projectIds: string[]) => {
    await projectApi.reorder(projectIds);
  }, []);

  ////////////////
  // Effects
  ////////////////
  useEffect(() => {
    if (!enabled || !activeChat) return;
    void harnessCapabilityCatalogStore
      .getState()
      .load(capabilityUserId, activeCapabilityProjectId)
      .catch(() => undefined);
  }, [enabled, capabilityUserId, activeCapabilityProjectId, activeChat?.id]);

  useWorkspacePushLifecycle({
    account: enabled ? account : "",
    activeChatId: ui.activeChatId,
    view: ui.view,
    openChat: selectChat,
  });

  useWorkspaceTitle({
    chats: data.chats,
    activeChatId: ui.activeChatId,
    view: ui.view,
    enabled,
    loaded: data.loaded,
  });

  ////////////////
  // Context Value
  ////////////////
  // preact force-renders every subscriber whenever the provider's value fails a
  // `!=` check, so a fresh literal here repainted the whole workspace subtree on
  // any render of this provider — including ones driven by upstream auth or
  // settings ticks this tree does not read.
  const value = useMemo<WorkspaceContextValue>(
    () => ({
      chats: data.chats,
      projects: data.projects,
      activeChat,
      loaded: data.loaded,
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
      createProject,
      createChat,
      deleteChat,
      forkChat,
      renameChat,
      deleteProject,
      reorderProjects,
    }),
    [
      data.chats,
      data.projects,
      data.loaded,
      activeChat,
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
      createProject,
      createChat,
      deleteChat,
      forkChat,
      renameChat,
      deleteProject,
      reorderProjects,
    ],
  );

  return (
    <WorkspaceContext.Provider value={value}>
      {children}
    </WorkspaceContext.Provider>
  );
}
