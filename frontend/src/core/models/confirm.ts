import { type ReactNode } from "react";

export type ConfirmTone = "danger" | "neutral";

export interface ConfirmOptions {
  title: string;
  /** Sub-line under the title — the stakes, not a restatement of the question. */
  description?: string;
  /** What is about to happen, shown in the callout. */
  message: ReactNode;
  confirmLabel: string;
  cancelLabel?: string;
  tone?: ConfirmTone;
  /**
   * Optional work to run while the dialog stays open. A rejection is surfaced
   * inline instead of closing the dialog, so the user can retry or back out.
   */
  action?: () => Promise<unknown>;
  /** Button label while `action` is in flight. */
  pendingLabel?: string;
}

export type ConfirmFn = (options: ConfirmOptions) => Promise<boolean>;

/** What each platform's confirm dialog takes, so one provider can drive both. */
export interface ConfirmDialogProps {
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
}
