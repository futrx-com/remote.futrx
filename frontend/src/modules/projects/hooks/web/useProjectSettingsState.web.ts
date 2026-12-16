import { useCallback, useMemo, useState } from "preact/hooks";
import type { ProjectSettingsTab } from "@/core/models/routes.ts";
import { useConfirm } from "@/core/hooks/web/useConfirm.web.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/web/useWorkspaceContext.web.ts";
import { useProjectContainersController } from "@/modules/projects/hooks/web/useProjectContainersController.web.ts";
import { projectService } from "@/modules/projects/services/web/projectService.web.ts";
import type { SecretDraft } from "@/modules/projects/ui/web/project-containers/ProjectSecretsSection.web.tsx";
import type { ProjectSettingsContextValue } from "@/modules/projects/state/memory/web/ProjectSettingsContext.web.ts";

/**
 * Everything the project settings screen shares: the selected project, its
 * container controller, the unsaved secret draft, and tab switching that
 * guards that draft. `context` is null until a project is selected.
 */
export function useProjectSettingsState() {
  const workspace = useWorkspaceContext();
  const confirm = useConfirm();
  const activeTab = workspace.ui.projectSettingsTab;
  const controller = useProjectContainersController(
    workspace.projects,
    workspace.ui.settingsProjectId,
  );
  const project = controller.selectedProject;

  const [secretDraft, setDraft] = useState<SecretDraft>({ key: "", value: "" });
  const setSecretDraft = useCallback(
    (patch: Partial<SecretDraft>) =>
      setDraft((prev) => ({ ...prev, ...patch })),
    [],
  );
  const hasDraft = secretDraft.key.trim() !== "" || secretDraft.value !== "";

  // Leaving Secrets with an unsaved draft asks first; the draft is kept either way.
  const selectTab = useCallback(
    async (next: ProjectSettingsTab) => {
      if (!project || next === activeTab) return;
      if (activeTab === "secrets" && hasDraft) {
        const ok = await confirm({
          title: "Discard unsaved secret?",
          message: `You have an unsaved draft for "${secretDraft.key || "(no key)"}". Switching tabs will keep the draft — it will be here when you return.`,
          confirmLabel: "Switch anyway",
          cancelLabel: "Stay on Secrets",
          tone: "neutral",
        });
        if (!ok) return;
      }
      workspace.showProjectSettings(project.id, next);
    },
    [
      project,
      activeTab,
      hasDraft,
      secretDraft.key,
      confirm,
      workspace.showProjectSettings,
    ],
  );

  // The server pushes the renamed project to every open sidebar.
  const renameProject = useCallback(
    async (name: string) => {
      if (!project) return;
      await projectService.update(project.id, { name });
    },
    [project],
  );

  const deleteProject = useCallback(async () => {
    if (!project) return;
    await workspace.deleteProject(project.id);
    workspace.showChat();
  }, [project, workspace.deleteProject, workspace.showChat]);

  const context = useMemo<ProjectSettingsContextValue | null>(
    () =>
      project && {
        project,
        controller,
        secretDraft,
        setSecretDraft,
        renameProject,
        deleteProject,
      },
    [
      project,
      controller,
      secretDraft,
      setSecretDraft,
      renameProject,
      deleteProject,
    ],
  );

  return { project, controller, activeTab, selectTab, context };
}

export type ProjectSettingsState = ReturnType<typeof useProjectSettingsState>;
