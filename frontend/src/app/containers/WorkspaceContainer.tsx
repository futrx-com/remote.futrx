import { useAuthContext } from "@/state/context/AuthContext.tsx";
import { useSelfUpdate } from "@/state/hooks/server/useSelfUpdate.ts";
import { selfUpdateService } from "@/services/server/selfUpdateService.ts";
import { AppShell } from "@/ui/layout/AppShell.tsx";
import { NoChatSelected } from "@/ui/layout/NoChatSelected.tsx";
import { ChatSkeleton } from "@/ui/chat/ChatSkeleton.tsx";
import { CreateProjectModal } from "@/ui/projects/CreateProjectModal.tsx";
import { useWorkspaceContext } from "@/state/context/WorkspaceContext.tsx";
import { useCommandPalette } from "@/state/hooks/workspace/useCommandPalette.ts";
import { usePaletteSearch } from "@/state/hooks/workspace/useWorkspaceSearch.ts";
import { CommandPalette } from "@/ui/search/CommandPalette.tsx";
import { useWorkspaceCommands } from "@/state/hooks/workspace/useWorkspaceCommands.ts";
import { ChatContainer } from "@/app/containers/ChatContainer.tsx";
import { useActiveProjectExtensions } from "@/state/hooks/extensions/useActiveProjectExtensions.ts";
import { ProjectContainersContainer } from "@/app/containers/ProjectContainersContainer.tsx";
import { SettingsContainer } from "@/app/containers/SettingsContainer.tsx";
import { SidebarContainer } from "@/app/containers/SidebarContainer.tsx";

export function WorkspaceContainer() {
  const workspace = useWorkspaceContext();
  const { auth } = useAuthContext();
  const selfUpdate = useSelfUpdate(auth.authenticated && auth.isAdmin);
  const commands = useWorkspaceCommands();
  // The one caller of `useCommandPalette`: it binds the chord that toggles the
  // palette, and this is what renders the palette it toggles.
  const palette = useCommandPalette();
  const paletteSearch = usePaletteSearch(palette.open);
  // Two moments where there is no chat to render but one is still coming: the
  // snapshot has not landed, or it has and the initial-chat effect has not run
  // its pick yet. Both would otherwise flash the "Create your first project"
  // pitch at someone who already has projects.
  const chatPending =
    !workspace.loaded || (!workspace.activeChat && workspace.chats.length > 0);

  // The project the user is in right now: the one whose settings are open, or
  // the one owning the chat they are reading. Project-installed extensions
  // follow this; with neither, no project is active and only global ones show.
  useActiveProjectExtensions(
    workspace.ui.view === "project-containers"
      ? workspace.ui.containerProjectId
      : workspace.activeChat?.projectId
  );

  return (
    <AppShell sidebar={<SidebarContainer updateTag={auth.isAdmin ? selfUpdateService.availableTag(selfUpdate.status) : null} />}>
      {workspace.ui.view === "settings" ? (
        <SettingsContainer
          selfUpdate={selfUpdate}
          onBack={workspace.showChat}
          onHamburger={workspace.openSidebar}
          activeTab={workspace.ui.settingsTab}
          onTabChange={workspace.selectSettingsTab}
        />
      ) : workspace.ui.view === "project-containers" ? (
        <ProjectContainersContainer
          projects={workspace.projects}
          selectedProjectId={workspace.ui.containerProjectId}
          onBack={workspace.showChat}
          onHamburger={workspace.openSidebar}
          onDeleteProject={workspace.deleteProject}
        />
      ) : workspace.activeChat ? (
        <ChatContainer
          key={workspace.activeChat.id}
          chat={workspace.activeChat}
          projects={workspace.projects}
          onHamburger={workspace.openSidebar}
        />
      ) : chatPending ? (
        <ChatSkeleton onHamburger={workspace.openSidebar} />
      ) : (
        <NoChatSelected
          hasProjects={workspace.projects.length > 0}
          onNewProject={commands.newProject}
          onNewChat={() => commands.newChatInProject(undefined)}
          onHamburger={workspace.openSidebar}
        />
      )}
      <CreateProjectModal
        open={workspace.ui.createProjectOpen}
        projects={workspace.projects}
        onClose={workspace.closeCreateProject}
        onCreate={workspace.createProject}
      />
      <CommandPalette
        search={paletteSearch}
        open={palette.open}
        onClose={palette.close}
        onSelectChat={workspace.selectChat}
      />
    </AppShell>
  );
}
