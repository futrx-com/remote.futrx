import type { ReactNode } from "react";
import type { ConfirmTone } from "@/core/models/confirm.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { Modal } from "@/core/ui/mobile/Modal.tsx";

/**
 * The app-wide replacement for a system confirm: same card chrome as the
 * other modals, so a destructive prompt never drops the user back to the
 * platform's own dialog.
 */
export function ConfirmDialog({
  open,
  title,
  description,
  children,
  confirmLabel,
  cancelLabel = "Cancel",
  pendingLabel,
  tone = "danger",
  pending = false,
  error = "",
  onCancel,
  onConfirm,
}: {
  open: boolean;
  title: string;
  description?: string;
  children?: ReactNode;
  confirmLabel: string;
  cancelLabel?: string;
  pendingLabel?: string;
  tone?: ConfirmTone;
  pending?: boolean;
  error?: string;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const danger = tone === "danger";

  return (
    <Modal
      open={open}
      titleId="confirm-dialog-title"
      title={title}
      subtitle={description}
      busy={pending}
      width="sm"
      stacked
      onClose={onCancel}
      footer={
        <>
          <Button
            onClick={onCancel}
            disabled={pending}
            className="rounded-lg border border-line-strong px-3.5 py-2 text-[13px] text-ink-200"
          >
            {cancelLabel}
          </Button>
          <Button
            onClick={onConfirm}
            disabled={pending}
            className={`flex items-center gap-[7px] rounded-lg border px-[15px] py-2 text-[13px] font-semibold ${
              danger
                ? "border-accent-red/40 bg-accent-red text-ink-900"
                : "border-accent-blue/40 bg-accent-blue text-on-accent"
            }`}
          >
            {pending && <Ico name="Loader" className="h-3.5 w-3.5" />}
            <Span>{pending ? pendingLabel || "Working…" : confirmLabel}</Span>
          </Button>
        </>
      }
    >
      <Div
        className={`rounded-[10px] border px-3.5 py-3 text-[13px] leading-5 text-ink-200 ${
          danger
            ? "border-accent-red/25 bg-accent-red/[0.07]"
            : "border-line-strong bg-tint"
        }`}
      >
        {children}
      </Div>

      {!!error && (
        <Div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <Ico name="AlertCircle" className="mt-0.5 h-4 w-4 text-accent-red" />
          <Span className="flex-1 text-accent-red">{error}</Span>
        </Div>
      )}
    </Modal>
  );
}
