import { commandPaletteStore } from "@/modules/workspace/state/memory/commandPaletteStore.ts";

/** Open search without subscribing to its visibility or rebinding shortcuts. */
export function useOpenCommandPalette() {
  return commandPaletteStore.getState().openPalette;
}
