import type { VNode } from "preact";
import { useLayoutEffect } from "preact/hooks";
import { Router } from "preact-iso";
import type { SettingsTab } from "@/core/models/routes.ts";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/web/useWorkspaceContext.web.ts";
import { SettingsShell } from "@/core/ui/web/SettingsShell.web.tsx";
import { GLOBAL_SETTINGS_TABS } from "@/core/layouts/web/settings/tabs.web.ts";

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
  const hiddenFromUser =
    !auth.isAdmin &&
    GLOBAL_SETTINGS_TABS.some((tab) => tab.id === activeTab && tab.adminOnly);

  // A non-admin who opens an admin-only tab by URL lands on the first tab.
  useLayoutEffect(() => {
    if (hiddenFromUser) workspace.showSettings(GLOBAL_SETTINGS_TABS[0].id);
  }, [hiddenFromUser, workspace.showSettings]);

  const sections = groups.map(({ label, sections }) => ({
    label,
    items: sections.flatMap((id) =>
      GLOBAL_SETTINGS_TABS.filter(
        (tab) => tab.id === id && (auth.isAdmin || !tab.adminOnly),
      ),
    ),
  }));

  return (
    <SettingsShell<SettingsTab>
      title="Settings"
      groups={sections}
      activeId={activeTab}
      onSelect={workspace.selectSettingsTab}
      onBack={workspace.showChat}
    >
      {!hiddenFromUser && <Router>{children}</Router>}
    </SettingsShell>
  );
}
