import type { ComponentChildren } from "preact";
import { useAuthContext } from "@/modules/auth/state/memory/AuthContext.tsx";
import { useSelfUpdate } from "@/modules/server/hooks/useSelfUpdate.ts";
import { selfUpdateService } from "@/modules/server/services/selfUpdateService.ts";
import { AppShell } from "@/core/ui/AppShell.tsx";
import { CreateProjectModal } from "@/modules/projects/ui/CreateProjectModal.tsx";
import { useWorkspaceContext } from "@/modules/workspace/state/memory/WorkspaceContext.tsx";
import { useCommandPalette } from "@/modules/workspace/hooks/useCommandPalette.ts";
import { usePaletteSearch } from "@/modules/workspace/hooks/useWorkspaceSearch.ts";
import { CommandPalette } from "@/modules/workspace/ui/search/CommandPalette.tsx";
import { useActiveProjectExtensions } from "@/modules/extensions/hooks/useActiveProjectExtensions.ts";
import { SidebarContainer } from "@/modules/workspace/ui/SidebarContainer.tsx";
import { WorkspaceProviders } from "@/app/state/WorkspaceProviders.tsx";
import { SelfUpdateContext } from "@/modules/server/state/memory/SelfUpdateContext.ts";

/** The chrome around every workspace page: sidebar, palette and modals. */
export function WorkspaceLayout({ children }: { children: ComponentChildren }) {
  const workspace = useWorkspaceContext();
  const { auth } = useAuthContext();
  const selfUpdate = useSelfUpdate(auth.authenticated && auth.isAdmin);
  // The one caller of `useCommandPalette`: it binds the chord that toggles the
  // palette, and this is what renders the palette it toggles.
  const palette = useCommandPalette();
  const paletteSearch = usePaletteSearch(palette.open);
  // The project the user is in right now: the one whose settings are open, or
  // the one owning the chat they are reading. Project-installed extensions
  // follow this; with neither, no project is active and only global ones show.
  useActiveProjectExtensions(
    workspace.ui.view === "project-settings"
      ? workspace.ui.settingsProjectId
      : workspace.activeChat?.projectId
  );

  return (
    <SelfUpdateContext.Provider value={selfUpdate}>
      <AppShell sidebar={<SidebarContainer updateTag={auth.isAdmin ? selfUpdateService.availableTag(selfUpdate.status) : null} />}>
        {children}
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
    </SelfUpdateContext.Provider>
  );
}

/** The signed-in workspace: its state around its chrome. `children` is the page router. */
export function WorkspaceRoute({ enabled, children }: { enabled: boolean; children: ComponentChildren }) {
  return (
    <WorkspaceProviders enabled={enabled}>
      <WorkspaceLayout>{children}</WorkspaceLayout>
    </WorkspaceProviders>
  );
}
