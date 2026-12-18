import { useLayoutEffect } from "react";
import { Suspense } from "react";
import { Outlet } from "react-router";
import type { SettingsTab } from "@/core/models/routes.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import { SettingsShell } from "@/core/ui/web/SettingsShell.web.tsx";
import { GLOBAL_SETTINGS_TABS } from "@/core/layouts/web/settings/tabs.web.ts";

import { GLOBAL_SETTINGS_GROUPS } from "@/core/constants/globalSettings.ts";

export function GlobalSettingsLayout() {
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

  const sections = GLOBAL_SETTINGS_GROUPS.map(({ label, sections }) => ({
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
      {!hiddenFromUser && (
        <Suspense>
          <Outlet />
        </Suspense>
      )}
    </SettingsShell>
  );
}
