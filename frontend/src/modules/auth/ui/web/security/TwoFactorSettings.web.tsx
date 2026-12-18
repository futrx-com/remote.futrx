import type { SecuritySettingsController } from "@/modules/auth/hooks/useSecuritySettings.ts";
import { useTwoFactorSettingsFlow } from "@/modules/auth/hooks/useTwoFactorSettingsFlow.ts";
import { Check, Key, Loader, ShieldCheck } from "@/core/ui/web/icons.web.tsx";
import { TwoFactorRecoveryCodes } from "@/modules/auth/ui/web/security/TwoFactorRecoveryCodes.web.tsx";
import { TwoFactorEnrollForm } from "@/modules/auth/ui/web/security/TwoFactorEnrollForm.web.tsx";
import { TwoFactorDisableForm } from "@/modules/auth/ui/web/security/TwoFactorDisableForm.web.tsx";
import { TwoFactorRegenerateForm } from "@/modules/auth/ui/web/security/TwoFactorRegenerateForm.web.tsx";

export function TwoFactorSettings({
  controller,
}: {
  controller: SecuritySettingsController;
}) {
  const { settings } = controller;
  const flow = useTwoFactorSettingsFlow(controller);

  const twoFactorEnabled = settings?.twoFactorEnabled ?? false;

  return (
    <section className="rounded-lg border border-line bg-surface overflow-hidden">
      <header className="px-4 py-3 flex items-start gap-3 border-b border-line">
        <div className="h-9 w-9 rounded-md bg-tint-strong border border-line grid place-items-center flex-none">
          <ShieldCheck className="w-4 h-4 text-ink-200" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2">
            <div className="text-[14.5px] font-semibold text-ink-50">
              Two-factor authentication
            </div>
            {twoFactorEnabled ? (
              <span className="inline-flex items-center gap-1 text-[11px] text-accent-green">
                <Check className="w-3.5 h-3.5" /> enabled
              </span>
            ) : (
              <span className="text-[11px] text-ink-400">not enabled</span>
            )}
          </div>
          <div className="text-[12px] text-ink-300 mt-1 leading-relaxed">
            Require a code from an authenticator app (or a recovery code) to
            sign in.
          </div>
        </div>
      </header>

      <div className="p-3.5 space-y-3">
        {flow.recoveryCodes && (
          <TwoFactorRecoveryCodes
            codes={flow.recoveryCodes}
            onDismiss={flow.dismissRecoveryCodes}
          />
        )}

        {!twoFactorEnabled && !flow.enrolling && !flow.recoveryCodes && (
          <button
            type="button"
            disabled={flow.busy}
            onClick={() => void flow.startEnrollment()}
            className="h-10 px-3 rounded-md bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[13px] font-medium disabled:opacity-50 inline-flex items-center gap-2"
          >
            {flow.busy && <Loader className="w-3.5 h-3.5 animate-spin" />}
            Set up two-factor authentication
          </button>
        )}

        {flow.enrolling && (
          <TwoFactorEnrollForm
            otpauthUrl={flow.otpauthUrl}
            secret={flow.secret}
            confirmCode={flow.confirmCode}
            setConfirmCode={flow.setConfirmCode}
            onConfirm={() => void flow.confirmEnrollment()}
            onCancel={flow.cancelEnrollment}
            busy={flow.busy}
          />
        )}

        {twoFactorEnabled && !flow.showDisable && !flow.showRegenerate && (
          <div className="flex items-center gap-2">
            <span className="text-[12.5px] text-ink-300">
              {settings?.recoveryCodesRemaining ?? 0} recovery codes remaining.
            </span>
            <button
              type="button"
              onClick={flow.showRegenerateForm}
              className="h-9 px-2.5 rounded bg-tint-strong hover:bg-tint-active text-ink-100 text-[12.5px] font-medium inline-flex items-center gap-1.5"
            >
              Regenerate codes
            </button>
            <button
              type="button"
              onClick={flow.showDisableForm}
              className="h-9 px-2.5 rounded bg-tint-strong hover:bg-tint-active text-ink-100 text-[12.5px] font-medium inline-flex items-center gap-1.5"
            >
              <Key className="w-3.5 h-3.5" /> Disable two-factor authentication
            </button>
          </div>
        )}

        {flow.showDisable && (
          <TwoFactorDisableForm
            code={flow.disableCode}
            setCode={flow.setDisableCode}
            onConfirm={() => void flow.disableTwoFactor()}
            onCancel={flow.cancelDisable}
            busy={flow.busy}
          />
        )}

        {flow.showRegenerate && (
          <TwoFactorRegenerateForm
            code={flow.regenerateCode}
            setCode={flow.setRegenerateCode}
            onConfirm={() => void flow.regenerateRecoveryCodes()}
            onCancel={flow.cancelRegenerate}
            busy={flow.busy}
          />
        )}

        {flow.error && (
          <div className="text-xs text-accent-red">{flow.error}</div>
        )}
      </div>
    </section>
  );
}
