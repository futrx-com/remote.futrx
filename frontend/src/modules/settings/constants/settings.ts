import type {
  AppearanceTheme,
  TextSize,
  UserSettings,
} from "@/modules/settings/models/settings.ts";

export const DEFAULT_USER_SETTINGS: UserSettings = {
  appearance: { theme: "system" },
  chat: {
    provider: "codex",
    accountId: "",
    model: "",
    mode: "default",
    reasoningEffort: "",
    serviceTier: "",
    approvalPolicy: "on-request",
    sandboxPolicy: "workspaceWrite",
  },
  projectChat: {
    provider: "codex",
    accountId: "",
    model: "",
    mode: "default",
    reasoningEffort: "",
    serviceTier: "",
    approvalPolicy: "on-request",
    sandboxPolicy: "workspaceWrite",
  },
  projectChats: {},
};

export const VALID_APPEARANCE_THEMES = new Set<AppearanceTheme>([
  "system",
  "dark",
  "light",
]);
/** What each text size multiplies font sizes by. The script in index.html
 *  repeats these for the first paint. */
export const TEXT_SCALES: Record<TextSize, number> = {
  small: 0.9,
  default: 1,
  large: 1.2,
};
export const SYSTEM_LIGHT_MEDIA_QUERY = "(prefers-color-scheme: light)";
