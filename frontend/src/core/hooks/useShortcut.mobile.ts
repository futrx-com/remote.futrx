import type { ShortcutChord } from "@/core/models/shortcuts.ts";

// Phones have no global keyboard shortcuts, so nothing is bound.
export function useShortcut(
  _matches: (chord: ShortcutChord) => boolean,
  _onMatch: (event: KeyboardEvent) => void,
  _options: { enabled?: boolean } = {},
): void {}
