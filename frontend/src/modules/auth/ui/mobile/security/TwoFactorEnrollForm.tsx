import { QrCode } from "@/core/ui/mobile/QrCode.tsx";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function TwoFactorEnrollForm({
  otpauthUrl,
  secret,
  confirmCode,
  setConfirmCode,
  onConfirm,
  onCancel,
  busy,
}: {
  otpauthUrl: string;
  secret: string;
  confirmCode: string;
  setConfirmCode: (code: string) => void;
  onConfirm: () => void;
  onCancel: () => void;
  busy: boolean;
}) {
  return (
    <Div className="space-y-3">
      <Div className="flex-col gap-3">
        <QrCode
          value={otpauthUrl}
          size={160}
          className="flex-none self-start rounded bg-white p-2"
        />
        <Div className="min-w-0 flex-1 space-y-1.5">
          <Span className="text-[12px] text-ink-300">
            Scan with your authenticator app, or enter this secret manually:
          </Span>
          <Div className="rounded border border-line bg-inset px-2.5 py-2">
            <Span className="text-[11.5px] text-ink-100">
              {secret}
            </Span>
          </Div>
        </Div>
      </Div>
      <Div className="space-y-1.5">
        <Span className="text-xs text-ink-300">
          Code from your authenticator app
        </Span>
        <Input
          keyboardType="number-pad"
          value={confirmCode}
          onChangeText={setConfirmCode}
          onSubmitEditing={onConfirm}
          className="h-10 w-full rounded-md border border-line bg-inset px-3 text-sm text-ink-100"
        />
      </Div>
      <Div className="flex items-center gap-2">
        <Button
          disabled={busy}
          onClick={onConfirm}
          className="inline-flex h-10 items-center justify-center gap-2 rounded-md bg-accent-blue/80 px-3 text-[13px] font-medium text-on-accent"
        >
          {busy && <Ico name="Loader" className="h-3.5 w-3.5" />}
          <Span>Confirm</Span>
        </Button>
        <Button
          onClick={onCancel}
          className="h-10 items-center justify-center rounded-md px-3 text-[13px] text-ink-300"
        >
          Cancel
        </Button>
      </Div>
    </Div>
  );
}
