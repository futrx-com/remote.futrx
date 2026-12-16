import { useContext } from "preact/hooks";
import { ConfirmContext } from "@/core/state/memory/web/ConfirmContext.web.ts";
import type { ConfirmFn } from "@/core/models/web/confirm.web.ts";

/** Reads the Confirm state; components use this instead of the context itself. */
export function useConfirm(): ConfirmFn {
  const value = useContext(ConfirmContext);
  if (!value) throw new Error("useConfirm must be used inside ConfirmProvider");
  return value;
}
