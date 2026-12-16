import type { ComponentChildren } from "preact";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useSelfUpdateContext } from "@/modules/server/hooks/web/useSelfUpdateContext.web.ts";
import { AppShell } from "@/modules/workspace/ui/web/layout/AppShell.web.tsx";
import { CreateProjectModal } from "@/modules/projects/ui/web/CreateProjectModal.web.tsx";
import { useWorkspaceContext } from "@/modules/workspace/hooks/web/useWorkspaceContext.web.ts";
import { useCommandPalette } from "@/modules/workspace/hooks/web/useCommandPalette.web.ts";
import { usePaletteSearch } from "@/modules/workspace/hooks/web/useWorkspaceSearch.web.ts";
import { CommandPalette } from "@/modules/workspace/ui/web/search/CommandPalette.web.tsx";
import { useActiveProjectExtensions } from "@/modules/applications/hooks/web/useActiveProjectExtensions.web.ts";
import { SidebarContainer } from "@/modules/workspace/ui/web/SidebarContainer.web.tsx";
import { WorkspaceProviders } from "@/core/providers/web/WorkspaceProviders.web.tsx";

/** The chrome around every workspace page: sidebar, palette and modals.
 *  Settings brings its own sidebar, so the chat one steps aside there. */
export function WorkspaceLayout({ children }: { children: ComponentChildren }) {
  const workspace = useWorkspaceContext();
  const { auth } = useAuthContext();
  const selfUpdate = useSelfUpdateContext();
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
      : workspace.activeChat?.projectId,
  );

  return (
    <>
      <AppShell
        sidebar={
          workspace.ui.view === "chat" && (
            <SidebarContainer
              updateTag={auth.isAdmin ? selfUpdate.updateTag : null}
            />
          )
        }
      >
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
    </>
  );
}

/** The signed-in workspace: its state around its chrome. `children` is the page router. */
export function WorkspaceRoute({
  enabled,
  children,
}: {
  enabled: boolean;
  children: ComponentChildren;
}) {
  return (
    <WorkspaceProviders enabled={enabled}>
      <WorkspaceLayout>{children}</WorkspaceLayout>
    </WorkspaceProviders>
  );
}
