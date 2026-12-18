// The mobile counterpart: the screens colour themselves from the settings, so
// all there is to do is remember the choice for the next launch.
import { VALID_APPEARANCE_THEMES } from "@/modules/settings/constants/settings";
import { browserStorageService } from "@/core/state/persistent/browserStorageService";
import type { AppearanceTheme } from "@/modules/settings/models/settings";

const THEME_KEY = "remote.theme.choice";

class AppearanceThemeState {
  apply(theme: AppearanceTheme): void {
    browserStorageService.writeString(THEME_KEY, theme);
  }

  remembered(): AppearanceTheme {
    const stored = browserStorageService.readString(THEME_KEY);
    return VALID_APPEARANCE_THEMES.has(stored as AppearanceTheme)
      ? (stored as AppearanceTheme)
      : "system";
  }

  observeSystemChanges(_theme: AppearanceTheme): (() => void) | undefined {
    return undefined;
  }
}

export const appearanceThemeState = new AppearanceThemeState();
