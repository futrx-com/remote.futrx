import { View } from "react-native";
import { usePasswordChangeForm } from "@/modules/auth/hooks/usePasswordChangeForm.mobile.ts";
import type { PasswordChangeInput } from "@/modules/auth/models/security.ts";
import { MIN_LOCAL_PASSWORD_LENGTH } from "@/modules/auth/constants/auth.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";

const inputClass =
  "w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100";

export function PasswordChangeForm({
  twoFactorEnabled,
  changePassword,
}: {
  twoFactorEnabled: boolean;
  changePassword: (input: PasswordChangeInput) => Promise<void>;
}) {
  const { fields, setField, submit, busy, error, success } =
    usePasswordChangeForm(twoFactorEnabled, changePassword);
  return (
    <Div className="overflow-hidden rounded-lg border border-line bg-surface">
      <View className="border-b border-line px-4 py-3">
        <Span
          accessibilityRole="header"
          className="text-[14.5px] font-semibold text-ink-50"
        >
          Password
        </Span>
        <Span className="mt-1 text-[12px] leading-relaxed text-ink-300">
          Changing your password signs out your other sessions. This browser
          stays signed in.
        </Span>
      </View>
      <Div className="space-y-3 p-3.5">
        <Div className="space-y-3" pointerEvents={busy ? "none" : "auto"}>
          <Div className="space-y-1.5">
            <Span className="text-xs text-ink-300">Current password</Span>
            <Input
              secureTextEntry
              value={fields.currentPassword}
              onChangeText={(value) => setField("currentPassword", value)}
              autoComplete="current-password"
              autoCapitalize="none"
              className={inputClass}
            />
          </Div>
          <Div className="space-y-1.5">
            <Span className="text-xs text-ink-300">New password</Span>
            <Input
              secureTextEntry
              value={fields.newPassword}
              onChangeText={(value) => setField("newPassword", value)}
              autoComplete="new-password"
              autoCapitalize="none"
              className={inputClass}
            />
            <Span className="text-xs text-ink-400">
              Use at least {MIN_LOCAL_PASSWORD_LENGTH} characters.
            </Span>
          </Div>
          <Div className="space-y-1.5">
            <Span className="text-xs text-ink-300">Confirm new password</Span>
            <Input
              secureTextEntry
              value={fields.confirmation}
              onChangeText={(value) => setField("confirmation", value)}
              autoComplete="new-password"
              autoCapitalize="none"
              className={inputClass}
            />
          </Div>
          {twoFactorEnabled && (
            <Div className="space-y-1.5">
              <Span className="text-xs text-ink-300">
                Authenticator code or recovery code
              </Span>
              <Input
                value={fields.code}
                onChangeText={(value) => setField("code", value)}
                autoComplete="one-time-code"
                autoCapitalize="none"
                autoCorrect={false}
                className={inputClass}
              />
            </Div>
          )}
          <Button
            disabled={busy}
            onClick={() => void submit()}
            className="h-10 items-center justify-center self-start rounded-md bg-accent-blue/80 px-3 text-[13px] font-medium text-on-accent"
          >
            {busy ? "Changing password…" : "Change password"}
          </Button>
        </Div>
        {!!error && (
          <Span accessibilityRole="alert" className="text-xs text-accent-red">
            {error}
          </Span>
        )}
        {success && (
          <Span
            accessibilityRole="summary"
            className="text-xs text-accent-green"
          >
            Password changed. Your other sessions were signed out.
          </Span>
        )}
      </Div>
    </Div>
  );
}
