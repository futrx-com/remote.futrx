import type { VNode } from "preact";
import { useCallback, useMemo, useState } from "preact/hooks";
import { Router } from "preact-iso";
import { projectApi } from "@/modules/projects/transport/http/projectApi.ts";
import type { ProjectSettingsTab } from "@/modules/workspace/models/workspace.ts";
import { useConfirm } from "@/core/state/ConfirmContext.ts";
import { useWorkspaceContext } from "@/modules/workspace/state/WorkspaceContext.tsx";
import { useProjectContainersController } from "@/modules/projects/hooks/useProjectContainersController.ts";
import { EmptyState } from "@/ui/EmptyState.tsx";
import { ChevronLeft, Loader, Menu, RotateCcw } from "@/ui/icons.tsx";
import type { SecretDraft } from "@/modules/projects/components/project-containers/ProjectSecretsSection.tsx";
import {
  ProjectSettingsContext,
  type ProjectSettingsContextValue,
} from "@/modules/projects/state/ProjectSettingsContext.ts";
import { PROJECT_SETTINGS_TABS } from "@/app/layouts/project-settings/tabs.ts";

/** `/projects/:projectId/settings/*`: header and tab navigation around the active tab's page. */
export function ProjectSettingsLayout({ children }: { children?: VNode[] }) {
  const workspace = useWorkspaceContext();
  const confirm = useConfirm();
  const activeTab = workspace.ui.projectSettingsTab;
  const activeTabDetails = PROJECT_SETTINGS_TABS.find((tab) => tab.id === activeTab) ?? PROJECT_SETTINGS_TABS[0];
  const controller = useProjectContainersController(workspace.projects, workspace.ui.settingsProjectId);
  const project = controller.selectedProject;

  const [secretDraft, setDraft] = useState<SecretDraft>({ key: "", value: "" });
  const setSecretDraft = useCallback(
    (patch: Partial<SecretDraft>) => setDraft((prev) => ({ ...prev, ...patch })),
    []
  );
  const hasDraft = secretDraft.key.trim() !== "" || secretDraft.value !== "";

  // Leaving Secrets with an unsaved draft asks first; the draft is kept either way.
  const selectTab = useCallback(async (next: ProjectSettingsTab) => {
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
  }, [project, activeTab, hasDraft, secretDraft.key, confirm, workspace.showProjectSettings]);

  // The server pushes the renamed project to every open sidebar.
  const renameProject = useCallback(async (name: string) => {
    if (!project) return;
    await projectApi.update(project.id, { name });
  }, [project]);

  const deleteProject = useCallback(async () => {
    if (!project) return;
    await workspace.deleteProject(project.id);
    workspace.showChat();
  }, [project, workspace.deleteProject, workspace.showChat]);

  const context = useMemo<ProjectSettingsContextValue | null>(() => project && {
    project,
    controller,
    secretDraft,
    setSecretDraft,
    renameProject,
    deleteProject,
  }, [project, controller, secretDraft, setSecretDraft, renameProject, deleteProject]);

  return (
    <div class="flex-1 flex flex-col min-h-0 overflow-hidden">
      <header class="codex-header top-chrome z-20 flex-none border-b border-line px-3 pb-2 flex items-center gap-2 min-h-[52px]">
        <button
          type="button"
          onClick={workspace.openSidebar}
          class="md:hidden h-10 w-10 text-ink-100 rounded-md hover:bg-tint-strong grid place-items-center"
          aria-label="Toggle sidebar"
        >
          <Menu class="w-5 h-5" />
        </button>
        <button
          type="button"
          onClick={workspace.showChat}
          class="hidden md:inline-flex items-center gap-1.5 h-10 px-2 text-ink-200 hover:text-ink-50
                 hover:bg-tint-strong rounded-md text-sm"
        >
          <ChevronLeft class="w-4 h-4" /> Chats
        </button>
        <div class="flex-1 min-w-0">
          <div class="text-[11px] text-ink-300">Projects</div>
          <div class="text-[15px] font-semibold text-ink-50 truncate">
            {project ? `${project.name} — settings` : "Project settings"}
          </div>
        </div>
        <button
          type="button"
          onClick={() => void controller.refresh()}
          disabled={controller.refreshing}
          class="h-10 w-10 rounded-md text-ink-300 hover:text-ink-50 hover:bg-tint-strong
                 disabled:cursor-wait grid place-items-center"
          aria-label="Refresh"
          title="Refresh"
        >
          {controller.refreshing ? <Loader class="w-4 h-4 animate-spin" /> : <RotateCcw class="w-4 h-4" />}
        </button>
      </header>

      <div class="flex-1 min-h-0 flex flex-col md:flex-row overflow-hidden">
        <ProjectSettingsNavigation
          activeTab={activeTab}
          onTabChange={selectTab}
          className="theme-submenu-surface hidden md:flex w-56 flex-none border-r border-line bg-inset p-3"
        />
        <ProjectSettingsNavigation
          activeTab={activeTab}
          onTabChange={selectTab}
          mobile
          className="theme-submenu-surface md:hidden flex-none border-b border-line bg-inset px-3 py-2 overflow-x-auto no-scrollbar"
        />

        <main
          id="project-settings-active-panel"
          role="tabpanel"
          class="flex-1 min-w-0 overflow-y-auto touch-scroll"
        >
          <div class="w-full px-4 py-5 md:px-6 md:py-7">
            <header class="mb-5">
              <h1 class="text-xl font-semibold text-ink-50">{activeTabDetails.label}</h1>
              <p class="mt-1 text-[13px] leading-relaxed text-ink-300">
                {activeTabDetails.description}
              </p>
            </header>

            {context ? (
              <ProjectSettingsContext.Provider value={context}>
                <Router>{children}</Router>
              </ProjectSettingsContext.Provider>
            ) : (
              <EmptyState text="Select a project from the sidebar." />
            )}
          </div>
        </main>
      </div>
    </div>
  );
}

function ProjectSettingsNavigation({
  activeTab,
  onTabChange,
  mobile = false,
  className,
}: {
  activeTab: ProjectSettingsTab;
  onTabChange: (tab: ProjectSettingsTab) => void | Promise<void>;
  mobile?: boolean;
  className: string;
}) {
  return (
    <aside class={className} aria-label="Project settings sections">
      <nav
        class={mobile ? "flex gap-1 min-w-max" : "w-full space-y-1"}
        role="tablist"
        aria-orientation={mobile ? "horizontal" : "vertical"}
      >
        {PROJECT_SETTINGS_TABS.map(({ id, label, Icon }) => {
          const active = id === activeTab;
          return (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={active}
              aria-controls="project-settings-active-panel"
              tabIndex={active ? 0 : -1}
              onClick={() => onTabChange(id)}
              class={`${mobile ? "h-9 px-3" : "w-full h-10 px-3"} rounded-md inline-flex items-center gap-2.5 border text-[13px] font-medium transition-colors ${
                active
                  ? "border-line bg-tint-strong text-ink-50"
                  : "border-transparent text-ink-300 hover:text-ink-100 hover:bg-tint"
              }`}
            >
              <Icon class={`w-4 h-4 flex-none ${active ? "text-accent-blue" : "text-ink-400"}`} />
              <span>{label}</span>
            </button>
          );
        })}
      </nav>
    </aside>
  );
}
