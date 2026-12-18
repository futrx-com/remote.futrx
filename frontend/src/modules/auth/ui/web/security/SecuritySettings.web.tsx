import { PasswordChangeForm } from "@/modules/auth/ui/web/security/PasswordChangeForm.web.tsx";
import type { SecuritySettingsController } from "@/modules/auth/hooks/useSecuritySettings.ts";
import { SecurityAlertBanner } from "@/modules/auth/ui/web/security/SecurityAlertBanner.web.tsx";
import { SecurityPreferenceToggle } from "@/modules/auth/ui/web/security/SecurityPreferenceToggle.web.tsx";
import { SessionHistoryList } from "@/modules/auth/ui/web/security/SessionHistoryList.web.tsx";
import { TwoFactorSettings } from "@/modules/auth/ui/web/security/TwoFactorSettings.web.tsx";
import { Loader } from "@/core/ui/web/icons.web.tsx";

export function SecuritySettings({
  controller,
}: {
  controller: SecuritySettingsController;
}) {
  const { settings, loading, error } = controller;

  if (loading && !settings) {
    return (
      <div className="flex items-center gap-2 text-[13px] text-ink-300">
        <Loader className="w-4 h-4 animate-spin" /> Loading security settings…
      </div>
    );
  }

  return (
    <div className="space-y-4">
      {error && <div className="text-xs text-accent-red">{error}</div>}
      {settings?.securityAlert && (
        <SecurityAlertBanner
          alert={settings.securityAlert}
          onAck={controller.acknowledgeAlert}
        />
      )}
      {settings?.passwordSignIn && (
        <PasswordChangeForm
          twoFactorEnabled={settings.twoFactorEnabled}
          changePassword={controller.changePassword}
        />
      )}
      <TwoFactorSettings controller={controller} />
      {settings?.twoFactorEnabled && (
        <SecurityPreferenceToggle
          title="Alert on depleted recovery codes"
          description="Show an alert when you are running low on recovery codes to avoid getting locked out."
          checked={settings.recoveryCodeAlertEnabled ?? false}
          onChange={controller.setRecoveryCodeAlertEnabled}
        />
      )}
      <SecurityPreferenceToggle
        title="Single active session"
        description="Signing in on a new device immediately signs you out everywhere else."
        checked={settings?.singleSessionEnabled ?? false}
        onChange={controller.setSingleSessionEnabled}
      />
      <SecurityPreferenceToggle
        title="Sign-in history"
        description="Keep a record of the devices and locations that have signed in to this account."
        checked={settings?.historyEnabled ?? false}
        onChange={controller.setHistoryEnabled}
      />
      {settings?.historyEnabled && (
        <SessionHistoryList sessions={settings.sessions} />
      )}
    </div>
  );
}
