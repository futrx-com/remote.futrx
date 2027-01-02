import { useWorkspaceChatGroups } from "@/modules/workspace/hooks/useWorkspaceChatGroups.ts";
import { useMarketplace } from "@/modules/applications/hooks/useMarketplace.ts";
import { useWorkspaceSidebar } from "@/modules/workspace/hooks/useWorkspaceSidebar.ts";
import { useCallback, useMemo } from "react";
import { useChatJumpNavigation } from "@/modules/workspace/hooks/useChatJumpNavigation.ts";
import { useMessageSearch } from "@/modules/chat/hooks/useMessageSearch.ts";
import type { SidebarDestination } from "@/modules/workspace/ui/web/sidebar/SidebarNav.tsx";
import {
  Activity,
  Bell,
  Download,
  InstallPackage,
  LogOut,
  Monitor,
  Server,
  Settings,
  ShieldCheck,
} from "@/core/ui/web/icons.tsx";
import type { SettingsTab } from "@/core/models/routes.ts";
import type { RowMenuItem } from "@/modules/workspace/ui/web/RowMenu.tsx";
import { Sidebar } from "@/core/layouts/workspace/Sidebar.web.tsx";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import { useSidebarState } from "@/modules/workspace/hooks/useSidebarState.ts";
import { useSidebarSearch } from "@/modules/workspace/hooks/useWorkspaceSearch.ts";
import { useWorkspaceCommands } from "@/modules/workspace/hooks/useWorkspaceCommands.ts";

import { useDesktop } from "@/core/hooks/useDesktop.web.ts";
import { useAccountSignOut } from "@/modules/auth/hooks/useAccountSignOut.web.ts";

export function SidebarContainer({ updateTag }: { updateTag: string | null }) {
  const { workspaceNavigationService } = useWorkspaceChatGroups();
  const { workspaceSidebarService } = useWorkspaceSidebar();

  const { auth } = useAuthContext();
  const marketplace = useMarketplace();
  const appUpdates = auth.isAdmin ? (marketplace?.updates.length ?? 0) : 0;
  const workspace = useWorkspaceContext();
  const sidebar = useSidebarState(
    workspace.ui.sidebarOpen,
    workspace.closeSidebar,
    workspace.projects,
    workspace.chats,
  );
  const commands = useWorkspaceCommands();
  const signOut = useAccountSignOut(auth.email || auth.adminEmail);
  const desktop = useDesktop();
  const search = useSidebarSearch();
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

  const settingsTab =
    workspace.ui.view === "settings" ? workspace.ui.settingsTab : undefined;
  // Every destination also dismisses the phone drawer it was picked from.
  const go = (open: () => void) => () => {
    open();
    workspace.closeSidebar();
  };
  const destinations: SidebarDestination[] = [
    {
      id: "applications",
      label: "Applications",
      Icon: InstallPackage,
      onClick: go(() => workspace.showSettings("applications")),
      active: settingsTab === "applications",
      badge: appUpdates ? String(appUpdates) : undefined,
    },
  ];

  const settingsItem = (
    label: string,
    Icon: typeof Settings,
    tab?: SettingsTab,
    badge?: string,
  ): RowMenuItem => ({
    label,
    icon: <Icon className="h-3.5 w-3.5" />,
    badge,
    onSelect: go(() => workspace.showSettings(tab)),
  });
  const accountItems: RowMenuItem[] = [
    settingsItem("Settings", Settings),
    settingsItem("Appearance", Monitor, "appearance"),
    settingsItem("Notifications", Bell, "notifications"),
    ...(auth.isAdmin ? [settingsItem("Usage", Activity, "usage")] : []),
    settingsItem("Security", ShieldCheck, "security"),
    settingsItem("Updates", Download, "updates", updateTag ?? undefined),
    ...(desktop.isDesktop
      ? [
          {
            label: "Switch account",
            icon: <Server className="h-3.5 w-3.5" />,
            separated: true,
            onSelect: desktop.changeServer,
          },
        ]
      : []),
    {
      label: "Log out",
      icon: <LogOut className="h-3.5 w-3.5" />,
      separated: true,
      onSelect: signOut,
    },
  ];

  return (
    <Sidebar
      destinations={destinations}
      onToggleSidebar={sidebar.toggleSidebarCollapsed}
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
      updateTag={updateTag}
      onOpenUsage={() => workspace.showSettings("usage")}
      onOpenUpdates={() => workspace.showSettings("updates")}
      accountItems={accountItems}
    />
  );
}
