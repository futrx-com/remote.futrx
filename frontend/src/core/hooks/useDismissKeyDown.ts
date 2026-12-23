import type { KeyboardEvent as ReactKeyboardEvent } from "react";
import { useCallback } from "react";
import { shortcutService } from "@/core/services/shortcutService.ts";

/**
 * Bind bare Escape to an element's keydown handler. The caller decides what
 * closes and whether the event keeps bubbling to enclosing surfaces.
 */
export function useDismissKeyDown(
  onDismiss: (event: ReactKeyboardEvent) => void,
): (event: ReactKeyboardEvent) => void {
  return useCallback(
    (event: ReactKeyboardEvent) => {
      if (shortcutService.isDismiss(event.nativeEvent)) onDismiss(event);
    },
    [onDismiss],
  );
}
