import { Linking } from "react-native";
import {
  AUTHENTICATION_MODE_OPTIONS,
  TLS_MODE_OPTIONS,
  type AuthenticationMode,
  type TLSMode,
} from "@/modules/email/constants/email-providers.ts";
import type { SMTPFormInput } from "@/modules/email/models/smtpSettingsForm.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { Select } from "@/core/ui/mobile/Select.tsx";

const inputClass =
  "w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100";

export function SMTPConnectionFields({
  form,
  onFromAddress,
  onHost,
  onPort,
  onTlsMode,
  onAuthentication,
  onUsername,
  onPassword,
}: {
  form: SMTPFormInput;
  onFromAddress: (value: string) => void;
  onHost: (value: string) => void;
  onPort: (value: string) => void;
  onTlsMode: (value: TLSMode) => void;
  onAuthentication: (value: AuthenticationMode) => void;
  onUsername: (value: string) => void;
  onPassword: (value: string) => void;
}) {
  const isGmail = form.providerId === "gmail";
  const authDisabled = form.authentication === "none";

  return (
    <Div className="space-y-3">
      {isGmail && (
        <Div className="rounded-md border border-line bg-tint p-2.5">
          <Span className="text-[12px] leading-relaxed text-ink-300">
            Your Google account needs 2-Step Verification enabled to generate an
            app password.
          </Span>
          <Button
            onClick={() =>
              void Linking.openURL("https://myaccount.google.com/apppasswords")
            }
            className="mt-2 inline-flex items-center gap-1 text-[12px] text-accent-blue"
          >
            <Span>Create a Gmail app password</Span>
            <Ico name="ExternalLink" className="h-3.5 w-3.5" />
          </Button>
        </Div>
      )}

      <Div className="space-y-1.5">
        <Span className="text-xs text-ink-300">Sender address</Span>
        <Input
          value={form.fromAddress}
          onChangeText={onFromAddress}
          autoComplete="off"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
          className={inputClass}
        />
      </Div>

      {!isGmail && (
        <Div className="flex gap-3">
          <Div className="min-w-0 flex-1 space-y-1.5">
            <Span className="text-xs text-ink-300">Host</Span>
            <Input
              value={form.host}
              onChangeText={onHost}
              autoComplete="off"
              autoCapitalize="none"
              autoCorrect={false}
              spellCheck={false}
              className={inputClass}
            />
          </Div>
          <Div className="min-w-0 flex-1 space-y-1.5">
            <Span className="text-xs text-ink-300">Port</Span>
            <Input
              keyboardType="number-pad"
              value={form.port}
              onChangeText={onPort}
              className={inputClass}
            />
          </Div>
        </Div>
      )}

      {!isGmail && (
        <Div className="flex gap-3">
          <Div className="min-w-0 flex-1 space-y-1.5">
            <Span className="text-xs text-ink-300">Security</Span>
            <Select
              value={form.tlsMode}
              onChange={(value) => onTlsMode(value as TLSMode)}
              ariaLabel="Security"
              className={inputClass}
              options={TLS_MODE_OPTIONS}
            />
          </Div>
          <Div className="min-w-0 flex-1 space-y-1.5">
            <Span className="text-xs text-ink-300">Authentication</Span>
            <Select
              value={form.authentication}
              disabled={form.tlsMode === "none"}
              onChange={(value) =>
                onAuthentication(value as AuthenticationMode)
              }
              ariaLabel="Authentication"
              className={inputClass}
              options={AUTHENTICATION_MODE_OPTIONS}
            />
          </Div>
        </Div>
      )}

      {form.tlsMode === "none" && (
        <Div className="rounded-md border border-line bg-tint p-2.5">
          <Span className="text-[12px] leading-relaxed text-ink-300">
            A plaintext connection only works with a trusted relay on a private
            network, and never carries a username or password.
          </Span>
        </Div>
      )}

      {!authDisabled && (
        <>
          <Div className="space-y-1.5">
            <Span className="text-xs text-ink-300">
              {isGmail ? "Gmail address" : "Username"}
            </Span>
            <Input
              value={form.username}
              onChangeText={onUsername}
              autoComplete="off"
              autoCapitalize="none"
              autoCorrect={false}
              spellCheck={false}
              className={inputClass}
            />
          </Div>
          <Div className="space-y-1.5">
            <Span className="text-xs text-ink-300">
              {isGmail ? "App password" : "Password"}
              {form.passwordConfigured
                ? " (leave blank to keep the current one)"
                : ""}
            </Span>
            <Input
              secureTextEntry
              value={form.password}
              onChangeText={onPassword}
              placeholder={isGmail ? "xxxx xxxx xxxx xxxx" : undefined}
              autoComplete="new-password"
              autoCapitalize="none"
              className={inputClass}
            />
          </Div>
        </>
      )}
    </Div>
  );
}
