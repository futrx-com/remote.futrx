import { useStore } from "zustand";
import { shortcutService } from "@/core/services/web/shortcutService.web.ts";
import { commandPaletteStore } from "@/modules/workspace/state/memory/web/commandPaletteStore.web.ts";
import { useShortcut } from "@/core/hooks/web/useShortcut.web.ts";

/**
 * Whether the palette is on screen, plus the chord that toggles it.
 *
 * Call this once, from whatever renders the palette: the shortcut is bound per
 * call, so a second caller would toggle the same flag twice per press and leave
 * it exactly where it was.
 */
export function useCommandPalette(): { open: boolean; close: () => void } {
  const open = useStore(commandPaletteStore, (state) => state.open);
  const close = useStore(commandPaletteStore, (state) => state.closePalette);
  const toggle = useStore(commandPaletteStore, (state) => state.togglePalette);

  useShortcut(shortcutService.isPalette, (event) => {
    // Browsers map Cmd/Ctrl+P to Print; preventDefault suppresses it.
    event.preventDefault();
    toggle();
  });

  return { open, close };
}
