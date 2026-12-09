import { useLayoutEffect, useRef } from "preact/hooks";
import "./settings.css";
import type { ProjectMeta } from "../../models/project";
import type { AppearanceTheme } from "../../models/settings";
import type { UserDirectory } from "../../state/hooks/users/useUserDirectory";
import type { AuditLog } from "../../state/hooks/admin/useAuditLog";
import type { ServerInfo } from "../../models/serverInfo";
import type { SelfUpdateStatus } from "../../models/selfUpdate";
import type { SecuritySettingsController } from "../../state/hooks/auth/useSecuritySettings";
import type { ComponentType } from "preact";
import type { PushNotifications } from "../../state/hooks/push/usePushNotifications";
import {
  Activity,
  Bell,
  Bot,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Download,
  Info,
  Mail,
  Menu,
  Monitor,
  Settings,
  ShieldCheck,
  InstallPackage,
  Users,
} from "../primitives/icons";
import { AppearanceSettings } from "./AppearanceSettings";
import { NotificationSettings } from "./NotificationSettings";
import { AgentAuthSettingsList } from "./AgentAuthSettings";
import { EmailSettings } from "./email/EmailSettings";
import { AuditLogSettings } from "./AuditLogSettings";
import { GoogleOAuthSettings } from "./GoogleOAuthSettings";
import { PermissionsSettings } from "./PermissionsSettings";
import { SecuritySettings } from "./SecuritySettings";
import { ServerInfoSettings } from "./ServerInfoSettings";
import { UpdatesSettings } from "./UpdatesSettings";
import { UsageSettings } from "./UsageSettings";
import { UsersPanel } from "../account/UsersPanel";
import { PLATFORM_SCOPE } from "../../config/constants/user-roles";
import type { UsageDashboard } from "../../state/hooks/usage/useUsageDashboard";
import { ApplicationsSection } from "../applications/ApplicationsSection";
import type { ApplicationsController } from "../../state/hooks/applications/useApplications";
import type { PermissionsController } from "../../state/hooks/permissions/usePermissionAdministration";

import type { SettingsTab } from "../../models/workspace";
import type { ReleaseNotesController } from "../../state/hooks/server/useReleaseNotes";
export type { SettingsTab } from "../../models/workspace";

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
    id: "agents",
    label: "Agents",
    description: "Configure coding-agent access and authentication.",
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
    Icon: InstallPackage,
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

const groups: Array<{ label: string; sections: SettingsTab[] }> = [
  { label: "Preferences", sections: ["appearance", "notifications", "security"] },
  { label: "Administration", sections: ["agents", "usage", "users", "permissions", "audit"] },
  { label: "Server", sections: ["applications", "email", "updates", "info"] },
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
          onClick={onHamburger}
          class="settings-menu h-10 w-10 text-ink-100 rounded-md hover:bg-tint-strong grid place-items-center"
          aria-label="Toggle sidebar"
        >
          <Menu class="w-5 h-5" />
        </button>
        <button
          type="button"
          onClick={onBack}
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
        <SettingsNavigation activeTab={activeTab} isAdmin={isAdmin} onTabChange={onTabChange} />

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

            {activeTab === "agents" && (
              isAdmin ? (
                <div class="settings-panel overflow-hidden">
                  <header class="px-4 py-3 border-b border-line">
                    <div class="text-[14.5px] font-semibold text-ink-50">Agent authentication</div>
                    <div class="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
                      Configure each agent using its declared host-managed, project-external, or no-auth flow.
                    </div>
                  </header>
                  <div class="p-4 space-y-3">
                    <AgentAuthSettingsList />
                  </div>
                </div>
              ) : (
                <SettingsNotice>
                  Agent authentication is managed by server administrators.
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
}: {
  activeTab: SettingsTab;
  isAdmin: boolean;
  onTabChange: (tab: SettingsTab) => void;
}) {
  const sections = groups.map(({ label, sections }) => ({
    label,
    items: sections.flatMap((id) =>
      tabs.filter((tab) => tab.id === id && (isAdmin || !tab.adminOnly)),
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
            const selected = tabs.find((tab) => tab.id === event.currentTarget.value);
            if (selected) onTabChange(selected.id);
          }}
        >
          {sections.map(({ label, items }) => (
            <optgroup key={label} label={label}>
              {items.map(({ id, label }) => <option key={id} value={id}>{label}</option>)}
            </optgroup>
          ))}
        </select>
        <ChevronDown class="h-4 w-4" />
      </label>
    </nav>
  );
}

function SettingsNotice({ children }: { children: string }) {
  return (
    <section class="rounded-card border border-line bg-surface p-4 text-[13px] leading-relaxed text-ink-300">
      {children}
    </section>
  );
}
