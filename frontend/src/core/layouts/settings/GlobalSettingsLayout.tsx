import "./settings.css";
import type { VNode } from "preact";
import { useLayoutEffect, useRef } from "preact/hooks";
import { Router } from "preact-iso";
import type { SettingsTab } from "@/core/models/routes.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Menu,
  Settings,
} from "@/core/ui/icons.tsx";
import { GLOBAL_SETTINGS_TABS } from "./tabs.ts";

const groups: Array<{ label: string; sections: SettingsTab[] }> = [
  {
    label: "Preferences",
    sections: ["appearance", "notifications", "security"],
  },
  {
    label: "Administration",
    sections: ["harnesses", "usage", "users", "permissions", "audit"],
  },
  { label: "Server", sections: ["applications", "email", "updates", "info"] },
];

export function GlobalSettingsLayout({ children }: { children?: VNode[] }) {
  const { auth } = useAuthContext();
  const workspace = useWorkspaceContext();
  const activeTab = workspace.ui.settingsTab;
  const activeTabDetails =
    GLOBAL_SETTINGS_TABS.find((tab) => tab.id === activeTab) ??
    GLOBAL_SETTINGS_TABS[0];
  const hiddenFromUser = activeTabDetails.adminOnly && !auth.isAdmin;

  // A non-admin who opens an admin-only tab by URL lands on the first tab.
  useLayoutEffect(() => {
    if (hiddenFromUser) workspace.showSettings(GLOBAL_SETTINGS_TABS[0].id);
  }, [hiddenFromUser, workspace.showSettings]);

  const panel = useRef<HTMLElement>(null);
  const ActiveIcon = activeTabDetails.Icon;

  useLayoutEffect(() => {
    panel.current?.scrollTo(0, 0);
  }, [activeTab]);

  return (
    <div class="settings-page flex flex-1 flex-col min-h-0 min-w-0 overflow-hidden">
      <header class="codex-header top-chrome z-20 flex-none border-b border-line px-3 pb-2 flex items-center gap-2 min-h-[52px]">
        <button
          type="button"
          onClick={workspace.openSidebar}
          class="settings-menu h-10 w-10 text-ink-100 rounded-md hover:bg-tint-strong grid place-items-center"
          aria-label="Toggle sidebar"
        >
          <Menu class="w-5 h-5" />
        </button>
        <button
          type="button"
          onClick={workspace.showChat}
          class="settings-back inline-flex items-center gap-1.5 h-10 px-2 text-ink-200 hover:text-ink-50
                 hover:bg-tint-strong rounded-md text-sm"
        >
          <ChevronLeft class="w-4 h-4" /> Chats
        </button>
        <div class="flex flex-1 min-w-0 items-center gap-2 text-sm font-semibold text-ink-50">
          <Settings class="h-4 w-4 text-ink-300" /> Settings
        </div>
      </header>

      <div class="settings-layout flex flex-1 min-h-0 overflow-hidden">
        <SettingsNavigation
          activeTab={activeTab}
          isAdmin={auth.isAdmin}
          onTabChange={workspace.selectSettingsTab}
        />

        <main
          ref={panel}
          aria-labelledby="settings-section-title"
          class="flex-1 min-w-0 min-h-0 overflow-y-auto touch-scroll"
        >
          <div class="settings-content" data-section={activeTab}>
            <header class="settings-section-heading">
              <span class="settings-section-icon" aria-hidden="true">
                <ActiveIcon class="h-5 w-5" />
              </span>
              <div class="min-w-0">
                <h1 id="settings-section-title">{activeTabDetails.label}</h1>
                <p>{activeTabDetails.description}</p>
              </div>
            </header>

            {!hiddenFromUser && <Router>{children}</Router>}
          </div>
        </main>
      </div>
    </div>
  );
}

function SettingsNavigation({
  activeTab,
  isAdmin,
  onTabChange,
}: {
  activeTab: SettingsTab;
  isAdmin: boolean;
  onTabChange: (tab: SettingsTab) => void;
}) {
  const sections = groups.map(({ label, sections }) => ({
    label,
    items: sections.flatMap((id) =>
      GLOBAL_SETTINGS_TABS.filter(
        (tab) => tab.id === id && (isAdmin || !tab.adminOnly),
      ),
    ),
  }));

  return (
    <nav class="settings-nav" aria-label="Settings sections">
      <div class="settings-nav-groups">
        {sections.map(({ label, items }) => (
          <div key={label} class="settings-nav-group">
            <h2>{label}</h2>
            {items.map(({ id, label, Icon }) => (
              <button
                key={id}
                type="button"
                aria-current={id === activeTab ? "page" : undefined}
                onClick={() => onTabChange(id)}
                class="settings-nav-item"
              >
                <Icon class="h-4 w-4 flex-none" />
                <span class="flex-1">{label}</span>
                {id === activeTab && <ChevronRight class="h-3.5 w-3.5" />}
              </button>
            ))}
          </div>
        ))}
      </div>
      <label class="settings-picker">
        <span class="sr-only">Settings section</span>
        <select
          value={activeTab}
          onChange={(event) => {
            const selected = GLOBAL_SETTINGS_TABS.find(
              (tab) => tab.id === event.currentTarget.value,
            );
            if (selected) onTabChange(selected.id);
          }}
        >
          {sections.map(({ label, items }) => (
            <optgroup key={label} label={label}>
              {items.map(({ id, label }) => (
                <option key={id} value={id}>
                  {label}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
        <ChevronDown class="h-4 w-4" />
      </label>
    </nav>
  );
}
