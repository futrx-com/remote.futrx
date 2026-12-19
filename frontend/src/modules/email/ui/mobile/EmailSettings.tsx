import { useEmailSettingsController } from "@/modules/email/hooks/useEmailSettingsController.ts";
import { BTN_PRIMARY, BTN_SECONDARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { EmailProviderSelector } from "@/modules/email/ui/mobile/EmailProviderSelector.tsx";
import { SMTPConnectionFields } from "@/modules/email/ui/mobile/SMTPConnectionFields.tsx";
import { SMTPTestPanel } from "@/modules/email/ui/mobile/SMTPTestPanel.tsx";

export function EmailSettings({
  defaultRecipient,
}: {
  defaultRecipient: string;
}) {
  const {
    configured,
    error,
    form,
    loading,
    remove,
    save,
    saving,
    selectProvider,
    sendTest,
    setAuthentication,
    setFromAddress,
    setHost,
    setPassword,
    setPort,
    setTlsMode,
    setUsername,
    testMessage,
    testing,
  } = useEmailSettingsController();

  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="flex items-start gap-3 border-b border-line px-4 py-3">
        <Div className="h-9 w-9 flex-none items-center justify-center rounded-md border border-line bg-tint">
          <Ico name="Mail" className="h-4 w-4 text-ink-200" />
        </Div>
        <Div className="min-w-0 flex-1">
          <Div className="flex items-center gap-2">
            <Span
              accessibilityRole="header"
              className="text-[14.5px] font-semibold text-ink-50"
            >
              Email delivery
            </Span>
            {loading ? (
              <Ico name="Loader" className="h-3.5 w-3.5 text-ink-300" />
            ) : configured ? (
              <Div className="inline-flex items-center gap-1 text-[11px] text-accent-green">
                <Ico name="Check" className="h-3.5 w-3.5" />
                <Span>configured</Span>
              </Div>
            ) : null}
          </Div>
          <Span className="mt-1 text-[12px] leading-relaxed text-ink-300">
            Send mail from this server through an SMTP account.
          </Span>
        </Div>
      </Div>

      <Div className="space-y-3 p-3">
        <EmailProviderSelector
          providerId={form.providerId}
          onSelect={selectProvider}
        />
        <SMTPConnectionFields
          form={form}
          onFromAddress={setFromAddress}
          onHost={setHost}
          onPort={setPort}
          onTlsMode={setTlsMode}
          onAuthentication={setAuthentication}
          onUsername={setUsername}
          onPassword={setPassword}
        />
        {!!error && <Span className="text-xs text-accent-red">{error}</Span>}
        <Div className="flex items-center gap-2">
          <Button
            disabled={saving || loading}
            onClick={() => void save()}
            className={BTN_PRIMARY}
          >
            {saving && <Ico name="Loader" className="h-3.5 w-3.5" />}
            <Span>
              {configured ? "Update email settings" : "Save email settings"}
            </Span>
          </Button>
          {configured && (
            <Button onClick={() => void remove()} className={BTN_SECONDARY}>
              Remove
            </Button>
          )}
        </Div>
      </Div>

      {configured && (
        <SMTPTestPanel
          defaultRecipient={defaultRecipient}
          testing={testing}
          testMessage={testMessage}
          onSendTest={sendTest}
        />
      )}
    </Div>
  );
}
