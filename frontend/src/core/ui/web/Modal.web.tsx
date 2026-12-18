import { type ReactNode } from "react";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";
import { CloseButton } from "@/core/ui/web/CloseButton.web.tsx";

const WIDTHS = {
  sm: "max-w-[440px]",
  md: "max-w-[480px]",
  lg: "max-w-[860px]",
} as const;

/**
 * The card chrome shared by every modal dialog: backdrop, title row with a
 * close button, a body, and an optional footer. Escape and backdrop clicks
 * close it, and both are ignored while `busy` so an in-flight request can't be
 * abandoned from the chrome.
 */
export function Modal({
  open,
  titleId,
  title,
  subtitle,
  busy = false,
  width = "md",
  stacked = false,
  footer,
  onClose,
  children,
}: {
  open: boolean;
  titleId: string;
  title: string;
  subtitle?: string;
  /** Blocks dismissal (Escape, backdrop, X, Cancel wiring is the caller's). */
  busy?: boolean;
  width?: keyof typeof WIDTHS;
  /** Sit above other modals (e.g. a confirm opened from inside a form). */
  stacked?: boolean;
  footer?: ReactNode;
  onClose: () => void;
  children: ReactNode;
}) {
  const close = () => {
    if (!busy) onClose();
  };
  useDismissShortcut(close, { enabled: open });

  if (!open) return null;

  return (
    <div
      className={`fixed inset-0 ${stacked ? "z-[60]" : "z-50"} flex items-center justify-center safe-dialog modal-dialog`}
    >
      <div
        className="absolute inset-0 bg-black/55 backdrop-blur-[3px] modal-backdrop-fade"
        onClick={close}
      />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        className={`theme-menu-surface modal-card-pop relative w-full ${WIDTHS[width]} max-h-full overflow-y-auto overflow-x-hidden rounded-[14px] border border-line bg-ink-800 text-ink-50 shadow-[0_24px_64px_rgba(0,0,0,.6)]`}
      >
        <div className="flex items-start justify-between gap-4 px-5 pb-3.5 pt-[18px]">
          <div className="flex flex-col gap-[3px]">
            <div
              id={titleId}
              className="text-[15px] font-semibold tracking-[-0.01em]"
            >
              {title}
            </div>
            {subtitle && (
              <div className="text-[12.5px] text-ink-300">{subtitle}</div>
            )}
          </div>
          <CloseButton onClick={close} disabled={busy} />
        </div>

        <div className="flex flex-col gap-3.5 border-t border-line p-5">
          {children}
        </div>

        {footer && (
          <div className="flex items-center justify-end gap-2 border-t border-line bg-tint px-5 py-3.5">
            {footer}
          </div>
        )}
      </div>
    </div>
  );
}
