import { useDownloadRecoveryCodes } from "@/modules/auth/hooks/useDownloadRecoveryCodes.mobile.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

const action =
  "inline-flex h-8 items-center justify-center gap-1.5 rounded bg-tint-strong px-2.5 text-[12px] font-medium text-ink-100";

export function TwoFactorRecoveryCodes({
  codes,
  onDismiss,
}: {
  codes: string[];
  onDismiss: () => void;
}) {
  const download = useDownloadRecoveryCodes(codes);

  return (
    <Div className="space-y-2 rounded-md border border-accent-yellow/30 bg-accent-yellow/[0.08] p-3">
      <Span className="text-[13px] font-medium text-ink-50">
        Save these recovery codes now — they won't be shown again.
      </Span>
      <Div className="flex flex-wrap gap-1.5">
        {codes.map((code) => (
          <Div
            key={code}
            className="w-[48%] rounded border border-line bg-inset px-2 py-1"
          >
            <Span className="font-mono text-[12.5px] text-ink-100">
              {code}
            </Span>
          </Div>
        ))}
      </Div>
      <Div className="flex flex-wrap items-center gap-2">
        <Button onClick={() => void download("pdf")} className={action}>
          <Ico name="Download" className="h-3.5 w-3.5" />
          <Span>Download PDF</Span>
        </Button>
        <Button onClick={() => void download("txt")} className={action}>
          <Ico name="FileText" className="h-3.5 w-3.5" />
          <Span>Download .txt</Span>
        </Button>
        <Button
          onClick={onDismiss}
          className="h-8 items-center justify-center rounded bg-tint-strong px-2.5 text-[12px] font-medium text-ink-100"
        >
          I've saved these codes
        </Button>
      </Div>
    </Div>
  );
}
