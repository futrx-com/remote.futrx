import { surfaceShortcutService } from "@/modules/chat/services/surfaceShortcutService.ts";

const surfaceShortcuts = { surfaceShortcutService };

export function useSurfaceShortcuts() {
  return surfaceShortcuts;
}
