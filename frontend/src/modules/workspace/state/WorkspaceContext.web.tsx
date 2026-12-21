import { type ReactNode } from "react";
import { useCallback, useEffect, useMemo } from "react";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { useChatOperations } from "@/modules/chat/hooks/useChatOperations.ts";
import { useProjectOperations } from "@/modules/projects/hooks/useProjectOperations.ts";
import { useWorkspaceData } from "@/modules/workspace/hooks/useWorkspaceData.ts";
import { useWorkspacePushLifecycle } from "@/modules/notifications/hooks/useWorkspacePushLifecycle.web.ts";
import { useWorkspaceTitle } from "@/modules/workspace/hooks/useWorkspaceTitle.web.ts";
import { useWorkspaceNavigation } from "@/modules/workspace/hooks/useWorkspaceNavigation.web.ts";
import { useUserSettingsContext } from "@/modules/settings/hooks/useUserSettingsContext.ts";
import type { WorkspaceUiState } from "@/modules/workspace/models/workspace.ts";
import type { ProjectSettingsTab, SettingsTab } from "@/core/models/routes.ts";
import { workspaceSidebarService } from "@/modules/workspace/services/workspaceSidebarService.ts";
import { harnessCapabilityCatalogStore } from "@/core/state/memory/harnessCapabilityCatalogStore.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";

import {
  WorkspaceContext,
  type WorkspaceContextValue,
} from "@/modules/workspace/state/workspaceValue.ts";

export function WorkspaceProvider({
  enabled,
  children,
}: {
  enabled: boolean;
  children: ReactNode;
}) {
  ////////////////
  // Local State
  ////////////////
  const chatOperations = useChatOperations();
  const projectOperations = useProjectOperations();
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
      const project = await projectOperations.create(name);
      return project;
    },
    [projectOperations],
  );

  const createChat = useCallback(
    async (projectId?: string): Promise<ChatMeta> => {
      const chat = await chatOperations.create(
        chatOperations.createInput(settings, projectId, agentAuth.providers),
      );
      return activateNewChat(chat);
    },
    [settings, agentAuth.providers, activateNewChat, chatOperations],
  );

  const deleteChat = useCallback(
    async (chatId: string) => {
      await chatOperations.delete(chatId);
    },
    [chatOperations],
  );

  const forkChat = useCallback(
    async (chatId: string): Promise<ChatMeta> => {
      const chat = await chatOperations.fork(chatId);
      return activateNewChat(chat);
    },
    [activateNewChat, chatOperations],
  );

  const renameChat = useCallback(
    async (chatId: string, title: string) => {
      // The server pushes the renamed chat to every open sidebar; seeding the
      // response too means this one shows the new title without waiting for it.
      data.seedChat(await chatOperations.update(chatId, { title }));
    },
    [data.seedChat, chatOperations],
  );

  const deleteProject = useCallback(
    async (projectId: string) => {
      await projectOperations.delete(projectId);
      harnessCapabilityCatalogStore
        .getState()
        .removeProject(capabilityUserId, projectId);
    },
    [capabilityUserId, projectOperations],
  );

  const reorderProjects = useCallback(
    async (projectIds: string[]) => {
      await projectOperations.reorder(projectIds);
    },
    [projectOperations],
  );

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
  // React re-renders every subscriber whenever the provider's value fails a
  // `Object.is` check, so a fresh literal here repainted the whole workspace subtree on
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
