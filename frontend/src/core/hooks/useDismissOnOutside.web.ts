// Shared popover dismissal behaviour.
//
import { useEffect } from "react";
import { type RefObject } from "react";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";

/** Close on an outside pointer press or Escape, while `open`. */
export function useDismissOnOutside(
  open: boolean,
  onClose: () => void,
  rootRef: RefObject<HTMLElement | null>,
): void {
  useEffect(() => {
    if (!open) return;

    function closeOnOutsidePress(event: MouseEvent) {
      const target = event.target as Node | null;
      if (target && !rootRef.current?.contains(target)) onClose();
    }
    window.addEventListener("mousedown", closeOnOutsidePress);
    return () => window.removeEventListener("mousedown", closeOnOutsidePress);
  }, [open, onClose, rootRef]);

  // A menu opens over the drawer holding it, so it takes the Escape that
  // would otherwise close them both.
  useDismissShortcut(onClose, { enabled: open });
}
