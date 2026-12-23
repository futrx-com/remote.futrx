import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function TwoFactorRegenerateForm({
  code,
  setCode,
  onConfirm,
  onCancel,
  busy,
}: {
  code: string;
  setCode: (code: string) => void;
  onConfirm: () => void;
  onCancel: () => void;
  busy: boolean;
}) {
  return (
    <Div className="space-y-2">
      <Div className="space-y-1.5">
        <Span className="text-xs text-ink-300">
          Confirm with a current code or a recovery code to regenerate
        </Span>
        <Input
          value={code}
          onChangeText={setCode}
          autoCapitalize="none"
          autoCorrect={false}
          onSubmitEditing={onConfirm}
          className="h-10 w-full rounded-md border border-line bg-inset px-3 text-sm text-ink-100"
        />
      </Div>
      <Div className="flex items-center gap-2">
        <Button
          disabled={busy || !code}
          onClick={onConfirm}
          className="inline-flex h-9 items-center justify-center gap-2 rounded bg-accent-blue/80 px-2.5 text-[12.5px] font-medium text-on-accent"
        >
          {busy && <Ico name="Loader" className="h-3.5 w-3.5" />}
          <Span>Regenerate codes</Span>
        </Button>
        <Button
          onClick={onCancel}
          className="h-9 items-center justify-center rounded px-2.5 text-[12.5px] text-ink-300"
        >
          Cancel
        </Button>
      </Div>
    </Div>
  );
}
