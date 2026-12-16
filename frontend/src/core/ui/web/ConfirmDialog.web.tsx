import type { ComponentChildren } from "preact";
import { useEffect, useRef } from "preact/hooks";
import type { ConfirmTone } from "@/core/models/web/confirm.web.ts";
import { AlertCircle, Loader } from "@/core/ui/web/icons.web.tsx";
import { Modal } from "@/core/ui/web/Modal.web.tsx";

/**
 * The app-wide replacement for window.confirm(): same card chrome as the
 * create/delete project modals, so a destructive prompt never drops the user
 * back to the browser's own dialog.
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
  children?: ComponentChildren;
  confirmLabel: string;
  cancelLabel?: string;
  pendingLabel?: string;
  tone?: ConfirmTone;
  pending?: boolean;
  error?: string;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const confirmRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) return;
    // Focus once the pop animation has started so the browser doesn't scroll a
    // half-positioned card into view.
    const timer = setTimeout(() => confirmRef.current?.focus(), 60);
    return () => clearTimeout(timer);
  }, [open, title]);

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
          <button
            type="button"
            onClick={onCancel}
            disabled={pending}
            class="rounded-lg border border-line-strong px-3.5 py-2 text-[13px] text-ink-200 transition-colors hover:bg-tint hover:text-ink-100 disabled:opacity-45"
          >
            {cancelLabel}
          </button>
          <button
            type="button"
            ref={confirmRef}
            onClick={onConfirm}
            disabled={pending}
            class={`inline-flex items-center gap-[7px] rounded-lg border px-[15px] py-2 text-[13px] font-semibold transition-colors disabled:cursor-not-allowed disabled:border-line disabled:bg-tint-strong disabled:text-ink-400 ${
              danger
                ? "border-accent-red/40 bg-accent-red text-ink-900 hover:bg-accent-red/90"
                : "border-accent-blue/40 bg-accent-blue text-on-accent hover:bg-accent-blue/90"
            }`}
          >
            {pending && <Loader class="h-3.5 w-3.5 animate-spin" />}
            {pending ? pendingLabel || "Working…" : confirmLabel}
          </button>
        </>
      }
    >
      <div
        class={`rounded-[10px] border px-3.5 py-3 text-[13px] leading-5 text-ink-200 ${
          danger
            ? "border-accent-red/25 bg-accent-red/[0.07]"
            : "border-line-strong bg-tint"
        }`}
      >
        {children}
      </div>

      {error && (
        <div class="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <AlertCircle class="mt-0.5 h-4 w-4 flex-none text-accent-red" />
          <div class="break-words text-accent-red">{error}</div>
        </div>
      )}
    </Modal>
  );
}
