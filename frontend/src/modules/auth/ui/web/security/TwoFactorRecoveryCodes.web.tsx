import { useDownloadRecoveryCodes } from "@/modules/auth/hooks/useDownloadRecoveryCodes.web.ts";
import { Download, FileText } from "@/core/ui/web/icons.web.tsx";

export function TwoFactorRecoveryCodes({
  codes,
  onDismiss,
}: {
  codes: string[];
  onDismiss: () => void;
}) {
  const download = useDownloadRecoveryCodes(codes);

  return (
    <div className="rounded-md border border-accent-yellow/30 bg-accent-yellow/[0.08] p-3 space-y-2">
      <div className="text-[13px] font-medium text-ink-50">
        Save these recovery codes now — they won't be shown again.
      </div>
      <div className="grid grid-cols-2 gap-1.5 font-mono text-[12.5px] text-ink-100">
        {codes.map((code) => (
          <div
            key={code}
            className="bg-inset border border-line rounded px-2 py-1"
          >
            {code}
          </div>
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          onClick={() => download("pdf")}
          className="h-8 px-2.5 rounded bg-tint-strong hover:bg-tint-active text-ink-100 text-[12px] font-medium inline-flex items-center gap-1.5"
        >
          <Download className="w-3.5 h-3.5" /> Download PDF
        </button>
        <button
          type="button"
          onClick={() => download("txt")}
          className="h-8 px-2.5 rounded bg-tint-strong hover:bg-tint-active text-ink-100 text-[12px] font-medium inline-flex items-center gap-1.5"
        >
          <FileText className="w-3.5 h-3.5" /> Download .txt
        </button>
        <button
          type="button"
          onClick={onDismiss}
          className="h-8 px-2.5 rounded bg-tint-strong hover:bg-tint-active text-ink-100 text-[12px] font-medium"
        >
          I've saved these codes
        </button>
      </div>
    </div>
  );
}
