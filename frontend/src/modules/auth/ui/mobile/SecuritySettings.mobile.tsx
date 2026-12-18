import { PasswordChangeForm } from "./PasswordChangeForm";
import { useState } from "react";
import { Text } from "react-native";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { useTimeFormat } from "@/core/hooks/useTimeFormat";
import { useSecuritySettings } from "@/modules/auth/hooks/useSecuritySettings";
import { useTwoFactorSettingsFlow } from "@/modules/auth/hooks/useTwoFactorSettingsFlow";

const actionClass =
  "min-h-10 justify-center rounded-control bg-tint-strong px-3 text-[13px] text-ink-100";

export function SecuritySettings() {
  const security = useSecuritySettings(true);
  const flow = useTwoFactorSettingsFlow(security);
  const { formatUnixDateTime } = useTimeFormat();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const settings = security.settings;
  const codeForm = flow.enrolling
    ? {
        code: flow.confirmCode,
        setCode: flow.setConfirmCode,
        submit: flow.confirmEnrollment,
        cancel: flow.cancelEnrollment,
        label: "Enable two-factor authentication",
      }
    : flow.showRegenerate
      ? {
          code: flow.regenerateCode,
          setCode: flow.setRegenerateCode,
          submit: flow.regenerateRecoveryCodes,
          cancel: flow.cancelRegenerate,
          label: "Regenerate codes",
        }
      : flow.showDisable
        ? {
            code: flow.disableCode,
            setCode: flow.setDisableCode,
            submit: flow.disableTwoFactor,
            cancel: flow.cancelDisable,
            label: "Disable two-factor authentication",
          }
        : undefined;

  async function save(change: () => Promise<void>) {
    if (saving) return;
    setSaving(true);
    setError("");
    try {
      await change();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setSaving(false);
    }
  }

  if (!settings)
    return (
      <Span className="text-sm text-ink-300">
        {security.error || "Loading security settings…"}
      </Span>
    );
  const preferences = [
    {
      label: "Single active session",
      value: settings.singleSessionEnabled,
      update: security.setSingleSessionEnabled,
    },
    {
      label: "Sign-in history",
      value: settings.historyEnabled,
      update: security.setHistoryEnabled,
    },
    ...(settings.twoFactorEnabled
      ? [
          {
            label: "Alert on depleted recovery codes",
            value: settings.recoveryCodeAlertEnabled,
            update: security.setRecoveryCodeAlertEnabled,
          },
        ]
      : []),
  ];

  return (
    <Div className="gap-3">
      {!!(error || flow.error || security.error) && (
        <Div accessibilityRole="alert" className="text-sm text-accent-red">
          {error || flow.error || security.error}
        </Div>
      )}
      {settings.passwordSignIn && (
        <PasswordChangeForm
          twoFactorEnabled={settings.twoFactorEnabled}
          changePassword={security.changePassword}
        />
      )}
      <Div className="gap-3 rounded-card border border-line bg-surface p-4">
        <Span className="text-[14.5px] font-semibold text-ink-50">
          Two-factor authentication
        </Span>
        <Span className="text-xs text-ink-300">
          Require a code from an authenticator app (or a recovery code) to sign
          in.
        </Span>
        {flow.recoveryCodes && (
          <Div className="gap-2">
            <Span className="text-sm font-semibold text-ink-100">
              Save your recovery codes
            </Span>
            <Text selectable className="font-mono text-sm text-ink-100">
              {flow.recoveryCodes.join("\n")}
            </Text>
            <Button className={actionClass} onClick={flow.dismissRecoveryCodes}>
              Done
            </Button>
          </Div>
        )}
        {flow.enrolling && (
          <Text selectable className="font-mono text-sm text-ink-100">
            {flow.secret}
          </Text>
        )}
        {codeForm ? (
          <Div className="gap-2">
            <Input
              accessibilityLabel="Authenticator or recovery code"
              placeholder="Authenticator or recovery code"
              value={codeForm.code}
              onChangeText={codeForm.setCode}
              autoCapitalize="none"
              autoCorrect={false}
              editable={!flow.busy}
              className="min-h-11 rounded-control border border-line-strong bg-inset text-sm text-ink-100"
              style={{ paddingHorizontal: 10 }}
            />
            <Button
              className={actionClass}
              disabled={flow.busy || !codeForm.code.trim()}
              onClick={() => void codeForm.submit()}
            >
              {codeForm.label}
            </Button>
            <Button
              className={actionClass}
              disabled={flow.busy}
              onClick={codeForm.cancel}
            >
              Cancel
            </Button>
          </Div>
        ) : settings.twoFactorEnabled ? (
          <Div className="gap-2">
            <Span className="text-xs text-ink-300">{`${settings.recoveryCodesRemaining} recovery codes remaining.`}</Span>
            <Button className={actionClass} onClick={flow.showRegenerateForm}>
              Regenerate codes
            </Button>
            <Button className={actionClass} onClick={flow.showDisableForm}>
              Disable two-factor authentication
            </Button>
          </Div>
        ) : (
          <Button
            className={actionClass}
            disabled={flow.busy}
            onClick={() => void flow.startEnrollment()}
          >
            Set up two-factor authentication
          </Button>
        )}
      </Div>
      <Div className="gap-2 rounded-card border border-line bg-surface p-4">
        {preferences.map(({ label, value, update }) => (
          <Button
            key={label}
            label={label}
            accessibilityRole="switch"
            accessibilityState={{ checked: value }}
            disabled={saving}
            onClick={() => void save(() => update(!value))}
            className="flex min-h-11 items-center gap-2 rounded-control px-2 text-sm text-ink-100"
          >
            <Span className="flex-1">{label}</Span>
            <Span className={value ? "text-accent-blue" : "text-ink-400"}>
              {value ? "On" : "Off"}
            </Span>
          </Button>
        ))}
      </Div>
      {settings.historyEnabled && (
        <Div className="gap-2 rounded-card border border-line bg-surface p-4">
          <Span className="text-sm font-semibold text-ink-50">
            Recent sign-ins
          </Span>
          {settings.sessions.map((session) => (
            <Span key={session.sid} className="text-xs text-ink-300">
              {[
                formatUnixDateTime(session.issuedAt),
                session.method,
                session.ip,
              ]
                .filter(Boolean)
                .join(" · ")}
            </Span>
          ))}
          {!settings.sessions.length && (
            <Span className="text-xs text-ink-400">No recorded sign-ins.</Span>
          )}
        </Div>
      )}
    </Div>
  );
}
