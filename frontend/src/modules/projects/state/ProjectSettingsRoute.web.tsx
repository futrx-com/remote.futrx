import { ProjectSettingsContext } from "@/modules/projects/state/ProjectSettingsContext.ts";
import { useProjectSettingsState } from "@/modules/projects/hooks/useProjectSettingsState.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import { ProjectSettingsLayout } from "@/modules/projects/ui/web/settings/ProjectSettingsLayout.tsx";

/** `/projects/:projectId/settings/*`: the shared project state around its frame. */
export function ProjectSettingsRoute() {
  const workspace = useWorkspaceContext();
  const state = useProjectSettingsState({
    projects: workspace.projects,
    projectId: workspace.ui.settingsProjectId,
    activeTab: workspace.ui.projectSettingsTab,
    showTab: workspace.showProjectSettings,
    deleteProject: workspace.deleteProject,
    showChat: workspace.showChat,
  });
  return (
    <ProjectSettingsContext.Provider value={state.context}>
      <ProjectSettingsLayout state={state} />
    </ProjectSettingsContext.Provider>
  );
}
