import {
  AUTHENTICATION_MODE_OPTIONS,
  TLS_MODE_OPTIONS,
  type AuthenticationMode,
  type TLSMode,
} from "@/modules/email/constants/email-providers.ts";
import type { SMTPFormInput } from "@/modules/email/models/smtpSettingsForm.ts";
import { ExternalLink } from "@/core/ui/web/icons.web.tsx";
import { Select } from "@/core/ui/web/Select.web.tsx";

const inputClass =
  "w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue";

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
    <div className="space-y-3">
      {isGmail && (
        <div className="rounded-md border border-line bg-tint p-2.5 text-[12px] text-ink-300 leading-relaxed">
          Your Google account needs 2-Step Verification enabled to generate an
          app password.
          <a
            href="https://myaccount.google.com/apppasswords"
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 mt-2 text-accent-blue hover:underline"
          >
            Create a Gmail app password <ExternalLink className="w-3.5 h-3.5" />
          </a>
        </div>
      )}

      <label className="block space-y-1.5">
        <span className="text-xs text-ink-300">Sender address</span>
        <input
          type="text"
          value={form.fromAddress}
          onInput={(e) =>
            onFromAddress((e.currentTarget as HTMLInputElement).value)
          }
          autoComplete="off"
          spellCheck={false}
          className={inputClass}
        />
      </label>

      {!isGmail && (
        <div className="grid grid-cols-2 gap-3">
          <label className="block space-y-1.5">
            <span className="text-xs text-ink-300">Host</span>
            <input
              type="text"
              value={form.host}
              onInput={(e) =>
                onHost((e.currentTarget as HTMLInputElement).value)
              }
              autoComplete="off"
              spellCheck={false}
              className={inputClass}
            />
          </label>
          <label className="block space-y-1.5">
            <span className="text-xs text-ink-300">Port</span>
            <input
              type="text"
              inputMode="numeric"
              value={form.port}
              onInput={(e) =>
                onPort((e.currentTarget as HTMLInputElement).value)
              }
              className={inputClass}
            />
          </label>
        </div>
      )}

      {!isGmail && (
        <div className="grid grid-cols-2 gap-3">
          <label className="block space-y-1.5">
            <span className="text-xs text-ink-300">Security</span>
            <Select
              value={form.tlsMode}
              onChange={(value) => onTlsMode(value as TLSMode)}
              ariaLabel="Security"
              className={inputClass}
              options={TLS_MODE_OPTIONS}
            />
          </label>
          <label className="block space-y-1.5">
            <span className="text-xs text-ink-300">Authentication</span>
            <Select
              value={form.authentication}
              disabled={form.tlsMode === "none"}
              onChange={(value) =>
                onAuthentication(value as AuthenticationMode)
              }
              ariaLabel="Authentication"
              className={`${inputClass} disabled:opacity-50`}
              options={AUTHENTICATION_MODE_OPTIONS}
            />
          </label>
        </div>
      )}

      {form.tlsMode === "none" && (
        <div className="rounded-md border border-line bg-tint p-2.5 text-[12px] text-ink-300 leading-relaxed">
          A plaintext connection only works with a trusted relay on a private
          network, and never carries a username or password.
        </div>
      )}

      {!authDisabled && (
        <>
          <label className="block space-y-1.5">
            <span className="text-xs text-ink-300">
              {isGmail ? "Gmail address" : "Username"}
            </span>
            <input
              type="text"
              value={form.username}
              onInput={(e) =>
                onUsername((e.currentTarget as HTMLInputElement).value)
              }
              autoComplete="off"
              spellCheck={false}
              className={inputClass}
            />
          </label>
          <label className="block space-y-1.5">
            <span className="text-xs text-ink-300">
              {isGmail ? "App password" : "Password"}
              {form.passwordConfigured && (
                <span className="text-ink-400">
                  {" "}
                  (leave blank to keep the current one)
                </span>
              )}
            </span>
            <input
              type="password"
              value={form.password}
              onInput={(e) =>
                onPassword((e.currentTarget as HTMLInputElement).value)
              }
              placeholder={isGmail ? "xxxx xxxx xxxx xxxx" : undefined}
              autoComplete="new-password"
              className={`${inputClass} placeholder:text-ink-400`}
            />
          </label>
        </>
      )}
    </div>
  );
}
