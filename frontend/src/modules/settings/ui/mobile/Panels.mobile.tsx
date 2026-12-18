import { NotificationSettings } from "@/modules/notifications/ui/mobile/NotificationSettings";
import { SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { ApplicationsSettings } from "@/modules/applications/ui/mobile/ApplicationsSettings";
import { PermissionsSettings } from "@/modules/permissions/ui/mobile/PermissionsSettings";
import { HarnessSettings } from "@/modules/harnesses/ui/mobile/HarnessSettings";
import { UsageSettings } from "@/modules/usage/ui/mobile/UsageSettings";
import { UsersSettings } from "@/modules/users/ui/mobile/UsersSettings";
import { AuditLogSettings } from "@/modules/audit/ui/mobile/AuditLogSettings";
import { UpdatesSettings } from "@/modules/server/ui/mobile/UpdatesSettings";
import { EmailSettings } from "@/modules/email/ui/mobile/EmailSettings";
import { ServerInfoSettings } from "@/modules/server/ui/mobile/ServerInfoSettings";
import { SecuritySettings } from "@/modules/auth/ui/mobile/SecuritySettings";
import { AppearanceSettings } from "@/modules/settings/ui/mobile/AppearanceSettings";
import { SettingsShell } from "@/core/ui/mobile/SettingsShell";
import { GLOBAL_SETTINGS_TABS } from "@/core/constants/globalSettings";
import { View } from "react-native";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";

export function Panel({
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

  return (
    <SettingsShell
      id={id}
      admin={s.session?.isAdmin === true}
      onSelect={change}
      onBack={() => change("")}
    >
      <View className="gap-4">
        {id === "applications" ? (
          <ApplicationsSettings
            admin={s.session?.isAdmin === true}
            onSettled={s.refreshExtensions}
          />
        ) : id === "appearance" ? (
          <AppearanceSettings
            theme={s.mode}
            busy={s.busy}
            onSelect={(theme) => void s.run(() => s.changeTheme(theme))}
          />
        ) : id === "security" ? (
          <SecuritySettings />
        ) : id === "info" ? (
          <ServerInfoSettings
            origin={s.origin}
            email={s.session?.email ?? ""}
            admin={s.session?.isAdmin === true}
          />
        ) : id === "email" ? (
          s.session?.isAdmin ? (
            <EmailSettings recipient={s.session.email} />
          ) : (
            <SettingsPanel
              title="Email delivery"
              icon="Mail"
              description="Email delivery is managed by server administrators."
            />
          )
        ) : id === "updates" ? (
          <UpdatesSettings admin={s.session?.isAdmin === true} />
        ) : id === "audit" ? (
          <AuditLogSettings
            origin={s.origin}
            admin={s.session?.isAdmin === true}
          />
        ) : id === "users" ? (
          <UsersSettings
            origin={s.origin}
            email={s.session?.email ?? ""}
            admin={s.session?.isAdmin === true}
          />
        ) : id === "harnesses" ? (
          <HarnessSettings admin={s.session?.isAdmin === true} />
        ) : id === "permissions" ? (
          <PermissionsSettings
            admin={s.session?.isAdmin === true}
            projects={s.projects}
          />
        ) : id === "usage" ? (
          <UsageSettings admin={s.session?.isAdmin === true} />
        ) : (
          <NotificationSettings
            origin={s.origin}
            account={s.session?.email ?? ""}
          />
        )}
      </View>
    </SettingsShell>
  );
}
