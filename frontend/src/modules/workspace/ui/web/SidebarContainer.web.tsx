import { useWorkspaceChatGroups } from "@/modules/workspace/hooks/web/useWorkspaceChatGroups.web.ts";
import { useMarketplace } from "@/modules/applications/hooks/web/useMarketplace.web.ts";
import { useWorkspaceSidebar } from "@/modules/workspace/hooks/web/useWorkspaceSidebar.web.ts";
import { useCallback, useMemo } from "preact/hooks";
import { useChatJumpNavigation } from "@/modules/workspace/hooks/web/useChatJumpNavigation.web.ts";
import { useMessageSearch } from "@/modules/chat/hooks/web/useMessageSearch.web.ts";
import type { SidebarDestination } from "@/modules/workspace/ui/web/sidebar/SidebarNav.web.tsx";
import {
  Activity,
  Bell,
  Download,
  InstallPackage,
  LogOut,
  Monitor,
  Settings,
  ShieldCheck,
} from "@/core/ui/web/icons.web.tsx";
import type { SettingsTab } from "@/core/models/routes.ts";
import type { RowMenuItem } from "@/modules/workspace/ui/web/sidebar/RowMenu.web.tsx";
import { Sidebar } from "@/modules/workspace/ui/web/sidebar/Sidebar.web.tsx";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/web/useWorkspaceContext.web.ts";
import { useSidebarState } from "@/modules/workspace/hooks/web/useSidebarState.web.ts";
import { useSidebarSearch } from "@/modules/workspace/hooks/web/useWorkspaceSearch.web.ts";
import { useWorkspaceCommands } from "@/modules/workspace/hooks/web/useWorkspaceCommands.web.ts";

import { useAccountSignOut } from "@/modules/auth/hooks/web/useAccountSignOut.web.ts";

export function SidebarContainer({ updateTag }: { updateTag: string | null }) {
  const { workspaceNavigationService } = useWorkspaceChatGroups();
  const { workspaceSidebarService } = useWorkspaceSidebar();

  const { auth } = useAuthContext();
  const marketplace = useMarketplace();
  const outdatedApps = auth.isAdmin
    ? (marketplace?.apps.filter((app) => app.installed && app.update) ?? [])
    : [];
  const appUpdates = outdatedApps.length;
  const workspace = useWorkspaceContext();
  const sidebar = useSidebarState(
    workspace.ui.sidebarOpen,
    workspace.closeSidebar,
  );
  const commands = useWorkspaceCommands();
  const signOut = useAccountSignOut(auth.email || auth.adminEmail);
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
    icon: <Icon class="h-3.5 w-3.5" />,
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
    {
      label: "Log out",
      icon: <LogOut class="h-3.5 w-3.5" />,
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
      appUpdatesKey={outdatedApps
        .map((app) => `${app.id}@${app.version}`)
        .join()}
      dismissedNotices={sidebar.dismissedNotices}
      onDismissNotice={sidebar.dismissNotice}
      onOpenApplications={() => workspace.showSettings("applications")}
      updateTag={updateTag}
      onOpenUpdates={() => workspace.showSettings("updates")}
      accountItems={accountItems}
    />
  );
}
