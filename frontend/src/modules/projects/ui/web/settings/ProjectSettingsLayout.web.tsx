import type { VNode } from "preact";
import { Router } from "preact-iso";
import type { ProjectSettingsTab } from "@/core/models/routes.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/web/useWorkspaceContext.web.ts";
import { EmptyState } from "@/core/ui/web/EmptyState.web.tsx";
import { Loader, RotateCcw } from "@/core/ui/web/icons.web.tsx";
import { SettingsShell } from "@/core/ui/web/SettingsShell.web.tsx";
import type { ProjectSettingsState } from "@/modules/projects/hooks/web/useProjectSettingsState.web.ts";
import { PROJECT_SETTINGS_TABS } from "@/modules/projects/constants/web/projectSettingsTabs.web.ts";

/** `/projects/:projectId/settings/*`: the settings frame around the active tab's page. */
export function ProjectSettingsLayout({
  state,
  children,
}: {
  state: ProjectSettingsState;
  children?: VNode[];
}) {
  const workspace = useWorkspaceContext();
  const { project, controller, activeTab, selectTab, context } = state;
  const name = project?.name ?? "Project";

  return (
    <SettingsShell<ProjectSettingsTab>
      title={`${name} settings`}
      groups={[{ label: name, items: PROJECT_SETTINGS_TABS }]}
      activeId={activeTab}
      onSelect={(tab) => void selectTab(tab)}
      onBack={workspace.showChat}
      actions={
        <button
          type="button"
          onClick={() => void controller.refresh()}
          disabled={controller.refreshing}
          class="inline-flex h-11 min-w-11 flex-none items-center justify-center gap-2 rounded-lg px-3 text-sm text-ink-100 hover:bg-tint-strong hover:text-ink-50 disabled:cursor-wait"
          aria-label={
            controller.refreshing
              ? "Refreshing project settings"
              : "Refresh project settings"
          }
          title="Refresh project settings"
        >
          {controller.refreshing ? (
            <Loader class="w-4 h-4 motion-safe:animate-spin" />
          ) : (
            <RotateCcw class="w-4 h-4" />
          )}
          <span class="hidden sm:inline">
            {controller.refreshing ? "Refreshing…" : "Refresh"}
          </span>
        </button>
      }
    >
      {context ? (
        <Router>{children}</Router>
      ) : (
        <EmptyState text="This project is not available." />
      )}
    </SettingsShell>
  );
}
