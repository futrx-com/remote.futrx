import type { ProjectMeta } from "@/models/project.ts";
import type { AppearanceTheme } from "@/models/settings.ts";
import type { UserDirectory } from "@/state/hooks/users/useUserDirectory.ts";
import type { AuditLog } from "@/state/hooks/admin/useAuditLog.ts";
import type { ServerInfo } from "@/models/serverInfo.ts";
import type { SelfUpdateStatus } from "@/models/selfUpdate.ts";
import type { SecuritySettingsController } from "@/state/hooks/auth/useSecuritySettings.ts";
import type { ComponentType } from "preact";
import type { PushNotifications } from "@/state/hooks/push/usePushNotifications.ts";
import {
  Activity,
  Bell,
  Bot,
  ChevronLeft,
  Download,
  Info,
  Mail,
  Menu,
  Monitor,
  ShieldCheck,
  Server,
  Users,
} from "@/ui/primitives/icons.tsx";
import { AppearanceSettings } from "@/ui/settings/AppearanceSettings.tsx";
import { NotificationSettings } from "@/ui/settings/NotificationSettings.tsx";
import { AgentAuthSettingsList } from "@/ui/settings/AgentAuthSettings.tsx";
import { EmailSettings } from "@/ui/settings/email/EmailSettings.tsx";
import { AuditLogSettings } from "@/ui/settings/AuditLogSettings.tsx";
import { GoogleOAuthSettings } from "@/ui/settings/GoogleOAuthSettings.tsx";
import { PermissionsSettings } from "@/ui/settings/PermissionsSettings.tsx";
import { SecuritySettings } from "@/ui/settings/SecuritySettings.tsx";
import { ServerInfoSettings } from "@/ui/settings/ServerInfoSettings.tsx";
import { UpdatesSettings } from "@/ui/settings/UpdatesSettings.tsx";
import { UsageSettings } from "@/ui/settings/UsageSettings.tsx";
import { UsersPanel } from "@/ui/account/UsersPanel.tsx";
import { PLATFORM_SCOPE } from "@/config/constants/user-roles.ts";
import type { UsageDashboard } from "@/state/hooks/usage/useUsageDashboard.ts";
import { ApplicationsSection } from "@/ui/applications/ApplicationsSection.tsx";
import type { ApplicationsController } from "@/state/hooks/applications/useApplications.ts";
import type { PermissionsController } from "@/state/hooks/permissions/usePermissionAdministration.ts";

import type { SettingsTab } from "@/models/workspace.ts";
import type { ReleaseNotesController } from "@/state/hooks/server/useReleaseNotes.ts";
export type { SettingsTab } from "@/models/workspace.ts";

const tabs: Array<{
  id: SettingsTab;
  label: string;
  description: string;
  Icon: ComponentType<{ class?: string }>;
  // Hidden from non-admins instead of showing a notice.
  adminOnly?: boolean;
}> = [
  {
    id: "appearance",
    label: "Appearance",
    description: "Choose how Remote looks on this device.",
    Icon: Monitor,
  },
  {
    id: "notifications",
    label: "Notifications",
    description: "Get alerted when an agent needs you.",
    Icon: Bell,
  },
  {
    id: "harnesses",
    label: "Harnesses",
    description: "Configure harness access and authentication.",
    Icon: Bot,
  },
  {
    id: "usage",
    label: "Usage",
    description: "Track token usage per project, user, provider, and model.",
    Icon: Activity,
    adminOnly: true,
  },
  {
    id: "users",
    label: "Users",
    description: "Control who can access this server.",
    Icon: Users,
  },
  {
    id: "permissions",
    label: "Permissions",
    description: "Roles, assignments, and bindings.",
    Icon: ShieldCheck,
  },
  {
    id: "audit",
    label: "Audit log",
    description: "Review who did what on this server.",
    Icon: Activity,
  },
  {
    id: "security",
    label: "Security",
    description: "Manage two-factor authentication, sessions, and sign-in history.",
    Icon: ShieldCheck,
  },
  {
    id: "applications",
    label: "Applications",
    description: "Install databases and services that run globally on this server.",
    Icon: Server,
  },
  {
    id: "updates",
    label: "Updates",
    description: "Check for new releases and install them.",
    Icon: Download,
  },
  {
    id: "info",
    label: "Info",
    description: "View details about the main parent server.",
    Icon: Info,
  },
  {
    id: "email",
    label: "Email",
    description: "Send mail from this server through SMTP.",
    Icon: Mail,
  },
];

export function SettingsPage({
  activeTab: requestedTab,
  currentEmail,
  isAdmin,
  googleOAuthEnabled,
  serverInfo,
  serverInfoLoading,
  serverInfoRefreshing,
  serverInfoError,
  selfUpdate,
  releaseNotes,
  selfUpdateLoading,
  selfUpdateChecking,
  selfUpdateApplying,
  selfUpdateRestarting,
  selfUpdateError,
  userDirectory,
  auditLog,
  usageDashboard,
  usageRebuilding,
  usageRebuildMessage,
  onRebuildUsage,
  appearanceTheme,
  appearanceLoading,
  appearanceSaving,
  appearanceError,
  push,
  security,
  onBack,
  onHamburger,
  onTabChange,
  onRefreshServerInfo,
  onCheckForUpdates,
  onApplyUpdate,
  onAppearanceThemeChange,
  applications,
  permissions,
  projects,
}: {
  activeTab: SettingsTab;
  currentEmail: string;
  isAdmin: boolean;
  googleOAuthEnabled: boolean;
  serverInfo: ServerInfo | null;
  serverInfoLoading: boolean;
  serverInfoRefreshing: boolean;
  serverInfoError: string | null;
  selfUpdate: SelfUpdateStatus | null;
  releaseNotes: ReleaseNotesController;
  selfUpdateLoading: boolean;
  selfUpdateChecking: boolean;
  selfUpdateApplying: boolean;
  selfUpdateRestarting: boolean;
  selfUpdateError: string | null;
  userDirectory: UserDirectory;
  auditLog: AuditLog;
  usageDashboard: UsageDashboard;
  usageRebuilding: boolean;
  usageRebuildMessage: string | null;
  onRebuildUsage: () => Promise<void>;
  appearanceTheme: AppearanceTheme;
  appearanceLoading: boolean;
  appearanceSaving: boolean;
  appearanceError: string | null;
  push: PushNotifications;
  security: SecuritySettingsController;
  onBack: () => void;
  onHamburger: () => void;
  onTabChange: (tab: SettingsTab) => void;
  onRefreshServerInfo: () => Promise<void>;
  onCheckForUpdates: () => Promise<void>;
  onApplyUpdate: (tag?: string) => Promise<void>;
  onAppearanceThemeChange: (theme: AppearanceTheme) => void;
  applications: ApplicationsController;
  permissions: PermissionsController;
  projects: ProjectMeta[];
}) {
  // A non-admin who opens an admin-only tab by URL lands on the first tab.
  const activeTab = tabs.some((tab) => tab.id === requestedTab && tab.adminOnly && !isAdmin)
    ? tabs[0].id
    : requestedTab;
  const activeTabDetails = tabs.find((tab) => tab.id === activeTab) ?? tabs[0];

  return (
    <div class="flex-1 flex flex-col min-h-0 overflow-hidden">
      <header class="codex-header top-chrome z-20 flex-none border-b border-line px-3 pb-2 flex items-center gap-2 min-h-[52px]">
        <button
          type="button"
          onClick={onHamburger}
          class="md:hidden h-10 w-10 text-ink-100 rounded-md hover:bg-tint-strong grid place-items-center"
          aria-label="Toggle sidebar"
        >
          <Menu class="w-5 h-5" />
        </button>
        <button
          type="button"
          onClick={onBack}
          class="hidden md:inline-flex items-center gap-1.5 h-10 px-2 text-ink-200 hover:text-ink-50
                 hover:bg-tint-strong rounded-md text-sm"
        >
          <ChevronLeft class="w-4 h-4" /> Chats
        </button>
        <div class="flex-1 min-w-0">
          <div class="text-[11px] text-ink-300">Preferences</div>
          <div class="text-[15px] font-semibold text-ink-50 truncate">Settings</div>
        </div>
      </header>

      <div class="flex-1 min-h-0 flex flex-col md:flex-row overflow-hidden">
        <SettingsNavigation
          activeTab={activeTab}
          isAdmin={isAdmin}
          onTabChange={onTabChange}
          className="theme-submenu-surface hidden md:flex w-56 flex-none border-r border-line bg-inset p-3"
        />
        <SettingsNavigation
          activeTab={activeTab}
          isAdmin={isAdmin}
          onTabChange={onTabChange}
          mobile
          className="theme-submenu-surface md:hidden flex-none border-b border-line bg-inset px-3 py-2 overflow-x-auto no-scrollbar"
        />

        <main
          id="settings-active-panel"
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

            {activeTab === "appearance" && (
              <AppearanceSettings
                theme={appearanceTheme}
                loading={appearanceLoading}
                saving={appearanceSaving}
                error={appearanceError}
                onThemeChange={onAppearanceThemeChange}
              />
            )}

            {activeTab === "notifications" && <NotificationSettings push={push} />}

            {activeTab === "harnesses" && (
              isAdmin ? (
                <div class="rounded-card border border-line bg-surface overflow-hidden">
                  <div class="px-4 py-3 border-b border-line">
                    <div class="text-[14.5px] font-semibold text-ink-50">Harness authentication</div>
                    <div class="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
                      Configure each harness using its declared host-managed, project-external, or no-auth flow.
                    </div>
                  </div>
                  <div class="p-3 space-y-3">
                    <AgentAuthSettingsList />
                  </div>
                </div>
              ) : (
                <SettingsNotice>
                  Harness authentication is managed by server administrators.
                </SettingsNotice>
              )
            )}

            {activeTab === "usage" && (
              <UsageSettings
                dashboard={usageDashboard}
                isAdmin={isAdmin}
                onRebuild={onRebuildUsage}
                rebuilding={usageRebuilding}
                rebuildMessage={usageRebuildMessage}
              />
            )}

            {activeTab === "users" && (
              <div class="space-y-4">
                {isAdmin && <GoogleOAuthSettings />}
                <UsersPanel
                  currentEmail={currentEmail}
                  isAdmin={isAdmin}
                  users={userDirectory.users}
                  loading={userDirectory.loading}
                  error={userDirectory.error}
                  canAddUsers={googleOAuthEnabled}
                  onAdd={userDirectory.add}
                  onRemove={userDirectory.remove}
                  onSetRole={userDirectory.setRole}
                  customRoles={permissions.roles}
                  bindings={permissions.bindings}
                  onBindRole={(userEmail, roleId) =>
                    permissions.addBinding({ roleId, userEmail, scope: PLATFORM_SCOPE })
                  }
                  onUnbindRole={(userEmail, roleId) =>
                    permissions.removeBinding({ roleId, userEmail, scope: PLATFORM_SCOPE })
                  }
                />
              </div>
            )}

            {activeTab === "audit" &&
              (isAdmin ? (
                <AuditLogSettings
                  entries={auditLog.entries}
                  filters={auditLog.filters}
                  loading={auditLog.loading}
                  loadingMore={auditLog.loadingMore}
                  hasMore={auditLog.hasMore}
                  error={auditLog.error}
                  exportUrl={auditLog.exportUrl}
                  onFiltersChange={auditLog.setFilters}
                  onRefresh={auditLog.refresh}
                  onLoadMore={auditLog.loadMore}
                />
              ) : (
                <SettingsNotice>
                  The audit log is visible to server administrators only.
                </SettingsNotice>
              ))}

            {activeTab === "security" && <SecuritySettings controller={security} />}

            {activeTab === "permissions" &&
              (isAdmin ? (
                <PermissionsSettings permissions={permissions} projects={projects} />
              ) : (
                <SettingsNotice>
                  Permissions are managed by server administrators.
                </SettingsNotice>
              ))}

            {activeTab === "applications" &&
              (isAdmin ? (
                <ApplicationsSection controller={applications} />
              ) : (
                <SettingsNotice>
                  Global applications are managed by server administrators.
                </SettingsNotice>
              ))}

            {activeTab === "updates" &&
              (isAdmin ? (
                <UpdatesSettings
                  releaseNotes={releaseNotes}
                  status={selfUpdate}
                  loading={selfUpdateLoading}
                  checking={selfUpdateChecking}
                  applying={selfUpdateApplying}
                  restarting={selfUpdateRestarting}
                  error={selfUpdateError}
                  onCheck={onCheckForUpdates}
                  onApply={onApplyUpdate}
                />
              ) : (
                <SettingsNotice>
                  Application updates are managed by server administrators.
                </SettingsNotice>
              ))}


            {activeTab === "info" && (
              <ServerInfoSettings
                currentEmail={currentEmail}
                isAdmin={isAdmin}
                info={serverInfo}
                loading={serverInfoLoading}
                refreshing={serverInfoRefreshing}
                error={serverInfoError}
                onRefresh={onRefreshServerInfo}
              />
            )}
            {activeTab === "email" && (
              isAdmin ? (
                <EmailSettings defaultRecipient={currentEmail} />
              ) : (
                <SettingsNotice>
                  Email delivery is managed by server administrators.
                </SettingsNotice>
              )
            )}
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
  mobile = false,
  className,
}: {
  activeTab: SettingsTab;
  isAdmin: boolean;
  onTabChange: (tab: SettingsTab) => void;
  mobile?: boolean;
  className: string;
}) {
  return (
    <aside class={className} aria-label="Settings sections">
      <nav
        class={mobile ? "flex gap-1 min-w-max" : "w-full space-y-1"}
        role="tablist"
        aria-orientation={mobile ? "horizontal" : "vertical"}
      >
        {tabs.filter((tab) => isAdmin || !tab.adminOnly).map(({ id, label, Icon }) => {
          const active = id === activeTab;
          return (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={active}
              aria-controls="settings-active-panel"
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

function SettingsNotice({ children }: { children: string }) {
  return (
    <section class="rounded-card border border-line bg-surface p-4 text-[13px] leading-relaxed text-ink-300">
      {children}
    </section>
  );
}
