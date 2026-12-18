import { useState } from "react";
import { Linking, type TextInputProps } from "react-native";
import { Button, Div, Ico, Input, Span } from "@/core/ui/mobile/Dom";
import { SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import {
  AUTHENTICATION_MODE_OPTIONS,
  TLS_MODE_OPTIONS,
} from "@/modules/email/constants/email-providers";
import { useEmailSettingsController } from "@/modules/email/hooks/useEmailSettingsController";

const action =
  "min-h-10 items-center justify-center rounded-md px-3 text-[13px] font-medium";
const field =
  "min-h-10 rounded-md border border-line-strong bg-inset text-sm text-ink-100";

function TextField({ label, ...props }: TextInputProps & { label: string }) {
  return (
    <Div className="min-w-0 flex-1 gap-1.5">
      <Span className="text-xs text-ink-300">{label}</Span>
      <Input
        accessibilityLabel={label}
        autoCapitalize="none"
        autoCorrect={false}
        className={field}
        style={{ paddingHorizontal: 12 }}
        {...props}
      />
    </Div>
  );
}

function SelectField<Value extends string>({
  label,
  value,
  options,
  onSelect,
  disabled,
}: {
  label: string;
  value: Value;
  options: { value: Value; label: string }[];
  onSelect: (value: Value) => void;
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  return (
    <Div className="min-w-0 flex-1 gap-1.5">
      <Span className="text-xs text-ink-300">{label}</Span>
      <Button
        label={label}
        disabled={disabled}
        accessibilityState={{ expanded: open && !disabled }}
        onClick={() => setOpen(!open)}
        className={`flex items-center gap-2 px-3 ${field}`}
      >
        <Span className="flex-1">
          {options.find((option) => option.value === value)?.label}
        </Span>
        <Ico name="ChevronDown" className="h-3.5 w-3.5 text-ink-400" />
      </Button>
      {open && !disabled && (
        <Div className="gap-1 rounded-md border border-line bg-raised p-1">
          {options.map((option) => (
            <Button
              key={option.value}
              accessibilityState={{ selected: option.value === value }}
              onClick={() => {
                onSelect(option.value);
                setOpen(false);
              }}
              className="min-h-9 justify-center rounded-md px-2 text-xs text-ink-100"
            >
              {option.label}
            </Button>
          ))}
        </Div>
      )}
    </Div>
  );
}

export function EmailSettings({ recipient }: { recipient: string }) {
  const email = useEmailSettingsController();
  const { form } = email;
  const [to, setTo] = useState(recipient);
  const [linkError, setLinkError] = useState("");
  const gmail = form.providerId === "gmail";
  return (
    <SettingsPanel
      title="Email delivery"
      icon="Mail"
      description="Send mail from this server through an SMTP account."
      actions={
        email.configured ? (
          <Span className="text-[11px] text-accent-green">Configured</Span>
        ) : undefined
      }
    >
      <Div className="gap-3 p-3">
        <Div className="flex gap-2">
          {(["gmail", "custom"] as const).map((provider) => (
            <Button
              key={provider}
              disabled={email.loading || email.saving}
              accessibilityState={{ selected: form.providerId === provider }}
              onClick={() => email.selectProvider(provider)}
              className={`flex-1 gap-0.5 rounded-md border px-3 py-2 text-xs text-ink-100 ${form.providerId === provider ? "border-accent-blue bg-tint" : "border-line"}`}
            >
              <Span className="font-medium">
                {provider === "gmail" ? "Gmail" : "Custom SMTP"}
              </Span>
              {provider === "gmail" && (
                <Span className="text-[10px] text-accent-green">
                  Recommended
                </Span>
              )}
              <Span className="text-[11px] text-ink-300">
                {provider === "gmail"
                  ? "Send through your Google account."
                  : "Any STARTTLS, implicit TLS, or relay server."}
              </Span>
            </Button>
          ))}
        </Div>
        {gmail && (
          <Div className="gap-2 rounded-md border border-line bg-tint p-2.5">
            <Span className="text-xs text-ink-300">
              Your Google account needs 2-Step Verification enabled to generate
              an app password.
            </Span>
            <Button
              onClick={() =>
                void Linking.openURL(
                  "https://myaccount.google.com/apppasswords",
                ).catch(() =>
                  setLinkError("Could not open Google Account settings."),
                )
              }
              className="self-start text-xs text-accent-blue"
            >
              Create a Gmail app password
            </Button>
          </Div>
        )}
        <TextField
          label="Sender address"
          value={form.fromAddress}
          onChangeText={email.setFromAddress}
          keyboardType="email-address"
        />
        {!gmail && (
          <>
            <Div className="flex gap-3">
              <TextField
                label="Host"
                value={form.host}
                onChangeText={email.setHost}
              />
              <TextField
                label="Port"
                value={form.port}
                onChangeText={email.setPort}
                keyboardType="number-pad"
              />
            </Div>
            <Div className="flex items-start gap-3">
              <SelectField
                label="Security"
                value={form.tlsMode}
                options={TLS_MODE_OPTIONS}
                onSelect={email.setTlsMode}
              />
              <SelectField
                label="Authentication"
                value={form.authentication}
                options={AUTHENTICATION_MODE_OPTIONS}
                onSelect={email.setAuthentication}
                disabled={form.tlsMode === "none"}
              />
            </Div>
          </>
        )}
        {form.tlsMode === "none" && (
          <Div className="rounded-md border border-line bg-tint p-2.5 text-xs text-ink-300">
            A plaintext connection only works with a trusted relay on a private
            network, and never carries a username or password.
          </Div>
        )}
        {form.authentication !== "none" && (
          <>
            <TextField
              label={gmail ? "Gmail address" : "Username"}
              value={form.username}
              onChangeText={email.setUsername}
            />
            <TextField
              label={gmail ? "App password" : "Password"}
              value={form.password}
              onChangeText={email.setPassword}
              secureTextEntry
              placeholder={
                form.passwordConfigured
                  ? "Leave blank to keep the current one"
                  : undefined
              }
            />
          </>
        )}
        {!!(email.error || linkError) && (
          <Div accessibilityRole="alert" className="text-xs text-accent-red">
            {email.error || linkError}
          </Div>
        )}
        <Div className="flex flex-wrap gap-2">
          <Button
            disabled={email.loading || email.saving}
            onClick={() => void email.save()}
            className={`${action} bg-accent-blue text-on-accent`}
          >
            {email.saving
              ? "Saving…"
              : email.configured
                ? "Update email settings"
                : "Save email settings"}
          </Button>
          {email.configured && (
            <Button
              disabled={email.saving}
              onClick={() => void email.remove()}
              className={`${action} border border-line text-ink-100`}
            >
              Remove
            </Button>
          )}
        </Div>
      </Div>
      {email.configured && (
        <Div className="gap-3 border-t border-line p-3">
          <TextField
            label="Test recipient"
            value={to}
            onChangeText={setTo}
            keyboardType="email-address"
          />
          <Button
            disabled={email.testing || !to.trim()}
            onClick={() => void email.sendTest(to.trim())}
            className={`${action} self-start border border-line text-ink-100`}
          >
            {email.testing ? "Sending…" : "Send test email"}
          </Button>
          {!!email.testMessage && (
            <Div
              accessibilityLiveRegion="polite"
              className="text-xs text-ink-300"
            >
              {email.testMessage}
            </Div>
          )}
        </Div>
      )}
    </SettingsPanel>
  );
}
