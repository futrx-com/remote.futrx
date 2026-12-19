import { PasswordChangeForm } from "@/modules/auth/ui/mobile/security/PasswordChangeForm.tsx";
import type { SecuritySettingsController } from "@/modules/auth/hooks/useSecuritySettings.ts";
import { SecurityAlertBanner } from "@/modules/auth/ui/mobile/security/SecurityAlertBanner.tsx";
import { SecurityPreferenceToggle } from "@/modules/auth/ui/mobile/security/SecurityPreferenceToggle.tsx";
import { SessionHistoryList } from "@/modules/auth/ui/mobile/security/SessionHistoryList.tsx";
import { TwoFactorSettings } from "@/modules/auth/ui/mobile/security/TwoFactorSettings.tsx";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function SecuritySettings({
  controller,
}: {
  controller: SecuritySettingsController;
}) {
  const { settings, loading, error } = controller;

  if (loading && !settings) {
    return (
      <Div className="flex items-center gap-2">
        <Ico name="Loader" className="h-4 w-4 text-ink-300" />
        <Span className="text-[13px] text-ink-300">
          Loading security settings…
        </Span>
      </Div>
    );
  }

  return (
    <Div className="space-y-4">
      {!!error && <Span className="text-xs text-accent-red">{error}</Span>}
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
    </Div>
  );
}
