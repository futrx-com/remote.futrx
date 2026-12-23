import type { AppearanceTheme } from "@/modules/settings/models/settings";

/** Mobile screens colour themselves from the settings, so nothing is painted. */
class AppearanceThemeDisplay {
  show(_theme: AppearanceTheme): void {}

  observeSystemChanges(
    _theme: AppearanceTheme,
    _onChange: () => void,
  ): (() => void) | undefined {
    return undefined;
  }
}

export const appearanceThemeDisplay = new AppearanceThemeDisplay();
