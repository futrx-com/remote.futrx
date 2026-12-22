import type { ComponentType, ReactNode } from "react";
import {
  ConfirmContext,
  useConfirmController,
} from "@/core/state/memory/ConfirmContext.ts";
import type { ConfirmDialogProps } from "@/core/models/confirm.ts";

/**
 * Binds the confirm state machine to the dialog that draws it. The platform's
 * app providers pass their own dialog, so `ConfirmContext` never imports one.
 */
export function ConfirmProvider({
  children,
  Dialog,
}: {
  children: ReactNode;
  Dialog: ComponentType<ConfirmDialogProps>;
}) {
  const { confirm, options, pending, error, cancel, accept } =
    useConfirmController();

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      <Dialog
        open={!!options}
        title={options?.title || ""}
        description={options?.description}
        confirmLabel={options?.confirmLabel || "Confirm"}
        cancelLabel={options?.cancelLabel}
        pendingLabel={options?.pendingLabel}
        tone={options?.tone}
        pending={pending}
        error={error}
        onCancel={cancel}
        onConfirm={() => void accept()}
      >
        {options?.message}
      </Dialog>
    </ConfirmContext.Provider>
  );
}
