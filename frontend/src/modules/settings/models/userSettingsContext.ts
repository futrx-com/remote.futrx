import type {
  AppearanceTheme,
  ChatSettings,
  UserSettings,
} from "@/modules/settings/models/settings.ts";

export interface UserSettingsContextValue {
  settings: UserSettings;
  loading: boolean;
  saving: boolean;
  error: string | null;
  refresh: () => Promise<void>;
  setTheme: (theme: AppearanceTheme) => Promise<void>;
  /** Saves preferences for one project, or for host chats without one. */
  setChatSettings: (
    projectId: string | undefined,
    chat: Partial<ChatSettings>,
  ) => Promise<void>;
}
