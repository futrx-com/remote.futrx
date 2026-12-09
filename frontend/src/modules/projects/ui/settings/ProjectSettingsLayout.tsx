import type { VNode } from "preact";
import { Router } from "preact-iso";
import type { ProjectSettingsTab } from "@/core/models/routes.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import { EmptyState } from "@/core/ui/EmptyState.tsx";
import { ChevronLeft, Loader, Menu, RotateCcw } from "@/core/ui/icons.tsx";
import type { ProjectSettingsState } from "@/modules/projects/hooks/useProjectSettingsState.ts";
import { PROJECT_SETTINGS_TABS } from "@/modules/projects/constants/projectSettingsTabs.ts";

/** `/projects/:projectId/settings/*`: header and tab navigation around the active tab's page. */
export function ProjectSettingsLayout({
  state,
  children,
}: {
  state: ProjectSettingsState;
  children?: VNode[];
}) {
  const workspace = useWorkspaceContext();
  const { project, controller, activeTab, selectTab, context } = state;
  const activeTabDetails =
    PROJECT_SETTINGS_TABS.find((tab) => tab.id === activeTab) ??
    PROJECT_SETTINGS_TABS[0];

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
          {controller.refreshing ? (
            <Loader class="w-4 h-4 animate-spin" />
          ) : (
            <RotateCcw class="w-4 h-4" />
          )}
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
              <h1 class="text-xl font-semibold text-ink-50">
                {activeTabDetails.label}
              </h1>
              <p class="mt-1 text-[13px] leading-relaxed text-ink-300">
                {activeTabDetails.description}
              </p>
            </header>

            {context ? (
              <Router>{children}</Router>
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
              <Icon
                class={`w-4 h-4 flex-none ${active ? "text-accent-blue" : "text-ink-400"}`}
              />
              <span>{label}</span>
            </button>
          );
        })}
      </nav>
    </aside>
  );
}
