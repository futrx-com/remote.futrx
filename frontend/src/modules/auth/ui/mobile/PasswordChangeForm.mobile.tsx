import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { MIN_LOCAL_PASSWORD_LENGTH } from "@/modules/auth/constants/auth";
import { usePasswordChangeForm } from "@/modules/auth/hooks/usePasswordChangeForm";
import type { PasswordChangeInput } from "@/modules/auth/models/security";

const fields = [
  ["currentPassword", "Current password"],
  ["newPassword", "New password"],
  ["confirmation", "Confirm new password"],
  ["code", "Authenticator code or recovery code"],
] as const;

export function PasswordChangeForm({
  twoFactorEnabled,
  changePassword,
}: {
  twoFactorEnabled: boolean;
  changePassword: (input: PasswordChangeInput) => Promise<void>;
}) {
  const form = usePasswordChangeForm(twoFactorEnabled, changePassword);
  return (
    <SettingsPanel
      title="Password"
      icon="ShieldCheck"
      description="Changing your password signs out your other sessions. This device stays signed in."
    >
      <Div className="gap-3 p-3.5">
        {fields
          .filter(([key]) => key !== "code" || twoFactorEnabled)
          .map(([key, label]) => (
            <Div key={key} className="gap-1.5">
              <Span className="text-xs text-ink-300">{label}</Span>
              <Input
                accessibilityLabel={label}
                value={form.fields[key]}
                onChangeText={(text) => form.setField(key, text)}
                editable={!form.busy}
                secureTextEntry={key !== "code"}
                autoCapitalize="none"
                autoCorrect={false}
                autoComplete={
                  key === "code"
                    ? "one-time-code"
                    : key === "currentPassword"
                      ? "current-password"
                      : "new-password"
                }
                className="min-h-10 rounded-md border border-line-strong bg-inset text-sm text-ink-100"
                style={{ paddingHorizontal: 10 }}
              />
              {key === "newPassword" && (
                <Span className="text-xs text-ink-400">{`Use at least ${MIN_LOCAL_PASSWORD_LENGTH} characters.`}</Span>
              )}
            </Div>
          ))}
        <Button
          onClick={() => void form.submit()}
          disabled={form.busy}
          className="min-h-10 self-start justify-center rounded-md bg-accent-blue px-3 text-[13px] font-medium text-on-accent"
        >
          {form.busy ? "Changing password…" : "Change password"}
        </Button>
        {!!form.error && (
          <Div accessibilityRole="alert" className="text-xs text-accent-red">
            {form.error}
          </Div>
        )}
        {form.success && (
          <Div
            accessibilityLiveRegion="polite"
            className="text-xs text-accent-green"
          >
            Password changed. Your other sessions were signed out.
          </Div>
        )}
      </Div>
    </SettingsPanel>
  );
}
