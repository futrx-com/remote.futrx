import { useEmailSettingsController } from "@/modules/email/hooks/useEmailSettingsController.ts";
import { Check, Loader, Mail } from "@/core/ui/web/icons.web.tsx";
import { EmailProviderSelector } from "@/modules/email/ui/web/EmailProviderSelector.web.tsx";
import { SMTPConnectionFields } from "@/modules/email/ui/web/SMTPConnectionFields.web.tsx";
import { SMTPTestPanel } from "@/modules/email/ui/web/SMTPTestPanel.web.tsx";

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
    <section className="rounded-card border border-line bg-surface overflow-hidden">
      <header className="px-4 py-3 flex items-start gap-3 border-b border-line">
        <div className="h-9 w-9 rounded-md bg-tint border border-line grid place-items-center flex-none">
          <Mail className="w-4 h-4 text-ink-200" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2">
            <div className="text-[14.5px] font-semibold text-ink-50">
              Email delivery
            </div>
            {loading ? (
              <Loader className="w-3.5 h-3.5 text-ink-300 animate-spin" />
            ) : configured ? (
              <span className="inline-flex items-center gap-1 text-[11px] text-accent-green">
                <Check className="w-3.5 h-3.5" /> configured
              </span>
            ) : null}
          </div>
          <div className="text-[12px] text-ink-300 mt-1 leading-relaxed">
            Send mail from this server through an SMTP account.
          </div>
        </div>
      </header>

      <form onSubmit={save} className="p-3 space-y-3">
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
        {error && <div className="text-xs text-accent-red">{error}</div>}
        <div className="flex items-center gap-2">
          <button
            type="submit"
            disabled={saving || loading}
            className="btn btn-primary disabled:opacity-50 inline-flex items-center gap-2"
          >
            {saving && <Loader className="w-3.5 h-3.5 animate-spin" />}
            {configured ? "Update email settings" : "Save email settings"}
          </button>
          {configured && (
            <button
              type="button"
              onClick={remove}
              className="btn btn-secondary disabled:opacity-50"
            >
              Remove
            </button>
          )}
        </div>
      </form>

      {configured && (
        <SMTPTestPanel
          defaultRecipient={defaultRecipient}
          testing={testing}
          testMessage={testMessage}
          onSendTest={sendTest}
        />
      )}
    </section>
  );
}
