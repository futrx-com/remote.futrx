import { surfaceShortcutService } from "@/modules/chat/services/surfaceShortcutService.web.ts";

const surfaceShortcuts = { surfaceShortcutService };

export function useSurfaceShortcuts() {
  return surfaceShortcuts;
}
