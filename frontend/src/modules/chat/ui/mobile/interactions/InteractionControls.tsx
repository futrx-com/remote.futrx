import { useApprovalSummary } from "@/modules/chat/hooks/useApprovalSummary.ts";
import { useState } from "react";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

export function RequestDetails({ input }: { input: Record<string, unknown> }) {
  const { approvalSummaryFields } = useApprovalSummary();

  const [open, setOpen] = useState(false);
  const fields = approvalSummaryFields(input);

  return (
    <Div className="space-y-2">
      {fields.length > 0 ? (
        <Div className="gap-2 rounded-control border border-line bg-canvas px-2.5 py-2">
          {fields.map((field) => (
            <Div className="min-w-0" key={field.label}>
              <Span className="text-[10px] font-semibold uppercase tracking-wide text-ink-400">
                {field.label}
              </Span>
              <Span className="mt-0.5 font-mono text-[11px] leading-relaxed text-ink-200">
                {field.value}
              </Span>
            </Div>
          ))}
        </Div>
      ) : (
        <Span className="rounded-control border border-line bg-canvas px-2.5 py-2 text-[11px] text-ink-400">
          No summary is available for this request.
        </Span>
      )}
      <Button
        onClick={() => setOpen((value) => !value)}
        className="rounded-control border border-line bg-canvas px-2.5 py-2"
      >
        <Span className="text-[11px] font-medium text-ink-300">
          Show full request details
        </Span>
        {open && (
          <Span className="mt-2 font-mono text-[10px] leading-relaxed text-ink-400">
            {JSON.stringify(input, null, 2)}
          </Span>
        )}
      </Button>
    </Div>
  );
}

export function DecisionButton({
  children,
  disabled,
  tone = "normal",
  onClick,
}: {
  children: string;
  disabled: boolean;
  tone?: "normal" | "danger";
  onClick: () => void;
}) {
  return (
    <Button
      disabled={disabled}
      onClick={onClick}
      className={`h-8 rounded-control border px-3 text-[11px] font-medium ${tone === "danger" ? "border-accent-red/40 text-accent-red" : "border-line-strong text-ink-200"}`}
    >
      {children}
    </Button>
  );
}
