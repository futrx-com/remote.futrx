import { shortcutService } from "@/core/services/web/shortcutService.web.ts";

const shortcut = { shortcutService };

export function useShortcutRules() {
  return shortcut;
}
