import { surfaceShortcutService } from "@/modules/chat/services/web/surfaceShortcutService.web.ts";

const surfaceShortcuts = { surfaceShortcutService };

export function useSurfaceShortcuts() {
  return surfaceShortcuts;
}
