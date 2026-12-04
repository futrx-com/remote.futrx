import { useCallback, useState } from "preact/hooks";
import { createPermissionAdministration } from "@/app/permissions.ts";
import { createAuditLog } from "@/app/audit.ts";
import {
  SettingsPage,
  type SettingsTab,
} from "@/ui/settings/SettingsPage.tsx";
import { useWorkspaceContext } from "@/state/context/WorkspaceContext.tsx";
import { useAuthContext } from "@/state/context/AuthContext.tsx";
import { useUserSettingsContext } from "@/state/context/UserSettingsContext.tsx";
import { useUserDirectory } from "@/state/hooks/users/useUserDirectory.ts";
import { usePermissionAdministration } from "@/state/hooks/permissions/usePermissionAdministration.ts";
import { useAuditLog } from "@/state/hooks/admin/useAuditLog.ts";
import { useSecuritySettings } from "@/state/hooks/auth/useSecuritySettings.ts";
import { useServerInfo } from "@/state/hooks/server/useServerInfo.ts";
import type { SelfUpdateController } from "@/state/hooks/server/useSelfUpdate.ts";
import { useReleaseNotes } from "@/state/hooks/server/useReleaseNotes.ts";
import { usePushNotifications } from "@/state/hooks/push/usePushNotifications.ts";
import { useUsageDashboard } from "@/state/hooks/usage/useUsageDashboard.ts";
import { usageApi } from "@/api/usageApi.ts";
import { useGlobalApplications } from "@/state/hooks/applications/useApplications.ts";
import { extensionHost } from "@/app/extensions/extensionHost.ts";
import { plural } from "@/shared/format/plural.ts";

export function SettingsContainer({
  selfUpdate,
  onBack,
  onHamburger,
  activeTab,
  onTabChange,
}: {
  selfUpdate: SelfUpdateController;
  onBack: () => void;
  onHamburger: () => void;
  activeTab: SettingsTab;
  onTabChange: (tab: SettingsTab) => void;
}) {
  const { auth } = useAuthContext();
  const { projects } = useWorkspaceContext();
  const userSettings = useUserSettingsContext();
  const userDirectory = useUserDirectory(auth.isAdmin);
  const serverInfo = useServerInfo(activeTab === "info");
  const [auditLogDependencies] = useState(createAuditLog);
  const auditLog = useAuditLog(activeTab === "audit" && auth.isAdmin, auditLogDependencies);
  const releaseNotes = useReleaseNotes(
    activeTab === "updates" && auth.isAdmin && !selfUpdate.status?.lastCheck?.error,
    selfUpdate.status?.lastCheck?.latestTag,
  );
  const security = useSecuritySettings(activeTab === "security");
  const [permissionAdministration] = useState(createPermissionAdministration);
  const permissions = usePermissionAdministration(
    (activeTab === "permissions" || activeTab === "users") && auth.isAdmin,
    permissionAdministration,
  );
  const applications = useGlobalApplications({
    enabled: activeTab === "applications" && auth.isAdmin,
    managesPackages: auth.isAdmin,
    onApplicationsSettled: extensionHost.sync,
  });
  const usageDashboard = useUsageDashboard(activeTab === "usage" && auth.isAdmin);
  const [usageRebuilding, setUsageRebuilding] = useState(false);
  const [usageRebuildMessage, setUsageRebuildMessage] = useState<string | null>(null);

  const rebuildUsage = useCallback(async () => {
    setUsageRebuilding(true);
    setUsageRebuildMessage(null);
    try {
      const result = await usageApi.rebuild();
      setUsageRebuildMessage(
        `Rebuilt ${result.records} ${plural(result.records, "record")} from ${result.chats} ${plural(result.chats, "chat")}.`
      );
      await usageDashboard.refresh();
    } catch (cause) {
      setUsageRebuildMessage(`Rebuild failed: ${(cause as Error).message}`);
    } finally {
      setUsageRebuilding(false);
    }
  }, [usageDashboard]);
  const push = usePushNotifications(
    activeTab === "notifications",
    auth.email || auth.adminEmail
  );

  return (
    <SettingsPage
      activeTab={activeTab}
      currentEmail={auth.email}
      isAdmin={auth.isAdmin}
      googleOAuthEnabled={auth.googleOAuthEnabled}
      serverInfo={serverInfo.info}
      serverInfoLoading={serverInfo.loading}
      serverInfoRefreshing={serverInfo.refreshing}
      serverInfoError={serverInfo.error}
      selfUpdate={selfUpdate.status}
      releaseNotes={releaseNotes}
      selfUpdateLoading={selfUpdate.loading}
      selfUpdateChecking={selfUpdate.checking}
      selfUpdateApplying={selfUpdate.applying}
      selfUpdateRestarting={selfUpdate.restarting}
      selfUpdateError={selfUpdate.error}
      userDirectory={userDirectory}
      auditLog={auditLog}
      usageDashboard={usageDashboard}
      usageRebuilding={usageRebuilding}
      usageRebuildMessage={usageRebuildMessage}
      onRebuildUsage={rebuildUsage}
      appearanceTheme={userSettings.settings.appearance.theme}
      appearanceLoading={userSettings.loading}
      appearanceSaving={userSettings.saving}
      appearanceError={userSettings.error}
      push={push}
      onBack={onBack}
      onHamburger={onHamburger}
      onTabChange={onTabChange}
      onRefreshServerInfo={serverInfo.refresh}
      onCheckForUpdates={selfUpdate.check}
      onApplyUpdate={selfUpdate.apply}
      onAppearanceThemeChange={(theme) => void userSettings.setTheme(theme)}
      security={security}
      applications={applications}
      permissions={permissions}
      projects={projects}
    />
  );
}
