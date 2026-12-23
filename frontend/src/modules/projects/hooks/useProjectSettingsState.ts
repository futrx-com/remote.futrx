import { useCallback, useMemo, useState } from "react";
import type { ProjectSettingsTab } from "@/core/models/routes.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { useProjectContainersController } from "@/modules/projects/hooks/useProjectContainersController.ts";
import { projectService } from "@/modules/projects/services/projectService.ts";
import type { SecretDraft } from "@/modules/projects/models/project.ts";
import type { ProjectSettingsContextValue } from "@/modules/projects/state/ProjectSettingsContext.ts";

/** What a platform's workspace gives the project settings screen. */
export interface ProjectSettingsSource {
  projects: ProjectMeta[];
  projectId: string | null;
  activeTab: ProjectSettingsTab;
  showTab: (projectId: string, tab: ProjectSettingsTab) => void;
  deleteProject: (projectId: string) => Promise<void>;
  showChat: () => void;
  /** Opens a chat by id, where the platform has no link to follow. */
  openChat?: (chatId: string) => void;
}

/**
 * Everything the project settings screen shares: the selected project, its
 * container controller, the unsaved secret draft, and tab switching that
 * guards that draft. `context` is null until a project is selected.
 */
export function useProjectSettingsState(workspace: ProjectSettingsSource) {
  const confirm = useConfirm();
  const activeTab = workspace.activeTab;
  const controller = useProjectContainersController(
    workspace.projects,
    workspace.projectId,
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
      workspace.showTab(project.id, next);
    },
    [project, activeTab, hasDraft, secretDraft.key, confirm, workspace.showTab],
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
        openChat: workspace.openChat,
      },
    [
      project,
      controller,
      secretDraft,
      setSecretDraft,
      renameProject,
      deleteProject,
      workspace.openChat,
    ],
  );

  return { project, controller, activeTab, selectTab, context };
}

export type ProjectSettingsState = ReturnType<typeof useProjectSettingsState>;
