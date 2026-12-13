import { shortcutService } from "@/core/services/shortcutService.ts";

const shortcut = { shortcutService };

export function useShortcutRules() {
  return shortcut;
}
