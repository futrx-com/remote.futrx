import { SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { ApplicationsSettingsPage } from "@/screens/settings/ui/mobile/applications.tsx";
import { PermissionsSettingsPage } from "@/screens/settings/ui/mobile/permissions.tsx";
import { HarnessesSettingsPage } from "@/screens/settings/ui/mobile/harnesses.tsx";
import { UsersSettingsPage } from "@/screens/settings/ui/mobile/users.tsx";
import { UpdatesSettingsPage } from "@/screens/settings/ui/mobile/updates.tsx";
import { EmailSettingsPage } from "@/screens/settings/ui/mobile/email.tsx";
import { SecuritySettingsPage } from "@/screens/settings/ui/mobile/security.tsx";
import { AppearanceSettingsPage } from "@/screens/settings/ui/mobile/appearance.tsx";
import { AuditSettingsPage } from "@/screens/settings/ui/mobile/audit.tsx";
import { InfoSettingsPage } from "@/screens/settings/ui/mobile/info.tsx";
import { NotificationsSettingsPage } from "@/screens/settings/ui/mobile/notifications.tsx";
import { UsageSettingsPage } from "@/screens/settings/ui/mobile/usage.tsx";
import { SettingsShell } from "@/core/ui/mobile/SettingsShell";
import {
  GLOBAL_SETTINGS_GROUPS,
  GLOBAL_SETTINGS_TABS,
} from "@/core/constants/globalSettings";
import { View } from "react-native";
import type { SettingsTab } from "@/core/models/routes";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";

export function GlobalSettingsLayout({
  state: s,
  id: requestedId,
  change,
}: {
  state: WorkspaceState;
  id: string;
  change: (name: string) => void;
}) {
  const id =
    GLOBAL_SETTINGS_TABS.find(
      (tab) => tab.id === requestedId && (!tab.adminOnly || s.session?.isAdmin),
    )?.id ?? "appearance";

  const groups = GLOBAL_SETTINGS_GROUPS.map(({ label, sections }) => ({
    label,
    items: sections.flatMap((section) =>
      GLOBAL_SETTINGS_TABS.filter(
        (tab) =>
          tab.id === section && (s.session?.isAdmin === true || !tab.adminOnly),
      ),
    ),
  }));

  return (
    <SettingsShell<SettingsTab>
      title="Settings"
      groups={groups}
      activeId={id}
      onSelect={change}
      onBack={() => change("")}
    >
      <View className="gap-4">
        {id === "applications" ? (
          <ApplicationsSettingsPage
            onApplicationsSettled={s.refreshExtensions}
            projectNames={
              new Map(s.projects.map((p) => [p.id, p.name || p.slug]))
            }
          />
        ) : id === "appearance" ? (
          <AppearanceSettingsPage />
        ) : id === "security" ? (
          <SecuritySettingsPage />
        ) : id === "info" ? (
          <InfoSettingsPage />
        ) : id === "email" ? (
          <EmailSettingsPage />
        ) : id === "updates" ? (
          <UpdatesSettingsPage />
        ) : id === "audit" ? (
          <AuditSettingsPage />
        ) : id === "users" ? (
          <UsersSettingsPage />
        ) : id === "harnesses" ? (
          <HarnessesSettingsPage />
        ) : id === "permissions" ? (
          <PermissionsSettingsPage projects={s.projects} />
        ) : id === "usage" ? (
          <UsageSettingsPage />
        ) : (
          <NotificationsSettingsPage />
        )}
      </View>
    </SettingsShell>
  );
}
