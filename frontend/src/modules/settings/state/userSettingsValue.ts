import { createContext } from "react";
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
  setChatSettings: (
    scope: "host" | "project",
    chat: Partial<ChatSettings>,
  ) => Promise<void>;
}

export const UserSettingsContext =
  createContext<UserSettingsContextValue | null>(null);
