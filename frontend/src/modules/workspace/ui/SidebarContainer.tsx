import { useOpenCommandPalette } from "@/modules/workspace/hooks/useCommandPalette.ts";
import { useWorkspaceChatGroups } from "@/modules/workspace/hooks/useWorkspaceChatGroups.ts";
import { useMarketplace } from "@/modules/applications/hooks/useMarketplace.ts";
import { useWorkspaceSidebar } from "@/modules/workspace/hooks/useWorkspaceSidebar.ts";
import { useCallback, useMemo } from "preact/hooks";
import { useChatJumpNavigation } from "@/modules/workspace/hooks/useChatJumpNavigation.ts";
import { useMessageSearch } from "@/modules/chat/hooks/useMessageSearch.ts";
import { WorkspaceNavigationRail } from "@/modules/workspace/ui/sidebar/WorkspaceNavigationRail.tsx";
import { Sidebar } from "@/modules/workspace/ui/sidebar/Sidebar.tsx";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import { useSidebarState } from "@/modules/workspace/hooks/useSidebarState.ts";
import { useSidebarSearch } from "@/modules/workspace/hooks/useWorkspaceSearch.ts";
import { useWorkspaceCommands } from "@/modules/workspace/hooks/useWorkspaceCommands.ts";

import { useAccountSignOut } from "@/modules/auth/hooks/useAccountSignOut.ts";

export function SidebarContainer({ updateTag }: { updateTag: string | null }) {
  const { workspaceNavigationService } = useWorkspaceChatGroups();
  const { workspaceSidebarService } = useWorkspaceSidebar();

  const { auth } = useAuthContext();
  const marketplace = useMarketplace();
  const appUpdates = auth.isAdmin
    ? (marketplace?.apps.filter((app) => app.installed && app.update).length ??
      0)
    : 0;
  const workspace = useWorkspaceContext();
  const sidebar = useSidebarState(
    workspace.ui.sidebarOpen,
    workspace.closeSidebar,
    workspace.projects,
    workspace.chats,
  );
  const commands = useWorkspaceCommands();
  const signOut = useAccountSignOut(auth.email || auth.adminEmail);
  const search = useSidebarSearch();
  const openPalette = useOpenCommandPalette();
  const messageSearch = useMessageSearch(search.query, search.selection);
  const titles = useMemo(
    () => new Map(workspace.chats.map((chat) => [chat.id, chat.title])),
    [workspace.chats],
  );
  const chatTitle = useCallback(
    (chatId: string) => titles.get(chatId) || "Untitled chat",
    [titles],
  );
  const openMessage = useChatJumpNavigation(search.query, workspace.selectChat);
  const model = useMemo(
    () => workspaceSidebarService.model(workspace.chats, workspace.projects),
    [workspace.chats, workspace.projects],
  );

  const newChat = () =>
    commands.newChatInProject(
      workspaceNavigationService.newChatProjectId(
        workspace.chats,
        workspace.projects,
        workspace.ui.activeChatId,
      ),
    );

  const activeDestination =
    workspace.ui.view === "chat"
      ? "home"
      : workspace.ui.view === "settings"
        ? workspace.ui.settingsTab
        : undefined;

  return (
    <Sidebar
      navigation={
        <WorkspaceNavigationRail
          activeDestination={activeDestination}
          sidebarCollapsed={sidebar.sidebarCollapsed}
          onToggleSidebar={sidebar.toggleSidebarCollapsed}
          updateTag={updateTag}
          onHome={() => {
            workspace.showChat();
            workspace.closeSidebar();
          }}
          onApplications={() => workspace.showSettings("applications")}
          onUpdates={() => workspace.showSettings("updates")}
        />
      }
      onNewChat={() => void newChat()}
      open={workspace.ui.sidebarOpen}
      model={model}
      search={search}
      loading={!workspace.loaded}
      collapsed={sidebar.collapsed}
      sidebarCollapsed={sidebar.sidebarCollapsed}
      activeChatId={workspace.ui.activeChatId}
      account={{
        email: auth.email,
        authenticated: auth.authenticated,
      }}
      onClose={workspace.closeSidebar}
      onOpenPalette={openPalette}
      onNewProject={commands.newProject}
      onNewChatInProject={commands.newChatInProject}
      onToggleProject={sidebar.toggleCollapsed}
      onSelectChat={workspace.selectChat}
      messageSearch={messageSearch}
      chatTitle={chatTitle}
      onOpenMessage={openMessage}
      onDeleteChat={commands.deleteChat}
      onToggleChatUnread={commands.toggleChatUnread}
      onForkChat={commands.forkChat}
      onRenameChat={commands.renameChat}
      onReorderProjects={commands.reorderProjects}
      onOpenProjectContainers={workspace.showProjectSettings}
      appUpdates={appUpdates}
      onOpenApplications={() => workspace.showSettings("applications")}
      updateTag={updateTag}
      onOpenUpdates={() => workspace.showSettings("updates")}
      onOpenSettings={() => workspace.showSettings()}
      onSignOut={signOut}
    />
  );
}
