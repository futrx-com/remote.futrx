import type { SecuritySettingsController } from "@/modules/auth/hooks/useSecuritySettings.ts";
import { useTwoFactorSettingsFlow } from "@/modules/auth/hooks/useTwoFactorSettingsFlow.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { TwoFactorRecoveryCodes } from "@/modules/auth/ui/mobile/security/TwoFactorRecoveryCodes.tsx";
import { TwoFactorEnrollForm } from "@/modules/auth/ui/mobile/security/TwoFactorEnrollForm.tsx";
import { TwoFactorDisableForm } from "@/modules/auth/ui/mobile/security/TwoFactorDisableForm.tsx";
import { TwoFactorRegenerateForm } from "@/modules/auth/ui/mobile/security/TwoFactorRegenerateForm.tsx";

const secondary =
  "inline-flex h-9 items-center justify-center gap-1.5 rounded bg-tint-strong px-2.5 text-[12.5px] font-medium text-ink-100";

export function TwoFactorSettings({
  controller,
}: {
  controller: SecuritySettingsController;
}) {
  const { settings } = controller;
  const flow = useTwoFactorSettingsFlow(controller);

  const twoFactorEnabled = settings?.twoFactorEnabled ?? false;

  return (
    <Div className="overflow-hidden rounded-lg border border-line bg-surface">
      <Div className="flex items-start gap-3 border-b border-line px-4 py-3">
        <Div className="h-9 w-9 flex-none items-center justify-center rounded-md border border-line bg-tint-strong">
          <Ico name="ShieldCheck" className="h-4 w-4 text-ink-200" />
        </Div>
        <Div className="min-w-0 flex-1">
          <Div className="flex items-center gap-2">
            <Span
              accessibilityRole="header"
              className="text-[14.5px] font-semibold text-ink-50"
            >
              Two-factor authentication
            </Span>
            {twoFactorEnabled ? (
              <Div className="inline-flex items-center gap-1 text-[11px] text-accent-green">
                <Ico name="Check" className="h-3.5 w-3.5" />
                <Span>enabled</Span>
              </Div>
            ) : (
              <Span className="text-[11px] text-ink-400">not enabled</Span>
            )}
          </Div>
          <Span className="mt-1 text-[12px] leading-relaxed text-ink-300">
            Require a code from an authenticator app (or a recovery code) to
            sign in.
          </Span>
        </Div>
      </Div>

      <Div className="space-y-3 p-3.5">
        {flow.recoveryCodes && (
          <TwoFactorRecoveryCodes
            codes={flow.recoveryCodes}
            onDismiss={flow.dismissRecoveryCodes}
          />
        )}

        {!twoFactorEnabled && !flow.enrolling && !flow.recoveryCodes && (
          <Button
            disabled={flow.busy}
            onClick={() => void flow.startEnrollment()}
            className="inline-flex h-10 items-center justify-center gap-2 self-start rounded-md bg-accent-blue/80 px-3 text-[13px] font-medium text-on-accent"
          >
            {flow.busy && <Ico name="Loader" className="h-3.5 w-3.5" />}
            <Span>Set up two-factor authentication</Span>
          </Button>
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
          <Div className="flex flex-wrap items-center gap-2">
            <Span className="text-[12.5px] text-ink-300">
              {settings?.recoveryCodesRemaining ?? 0} recovery codes remaining.
            </Span>
            <Button onClick={flow.showRegenerateForm} className={secondary}>
              Regenerate codes
            </Button>
            <Button onClick={flow.showDisableForm} className={secondary}>
              <Ico name="Key" className="h-3.5 w-3.5" />
              <Span>Disable two-factor authentication</Span>
            </Button>
          </Div>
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

        {!!flow.error && (
          <Span className="text-xs text-accent-red">{flow.error}</Span>
        )}
      </Div>
    </Div>
  );
}
