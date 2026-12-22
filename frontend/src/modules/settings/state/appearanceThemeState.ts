import { VALID_APPEARANCE_THEMES } from "@/modules/settings/constants/settings.ts";
import { STORAGE_KEYS } from "@/core/constants/storageKeys.ts";
import { browserStorageService } from "@/core/state/persistent/browserStorageService";
import { appearanceThemeDisplay } from "@/modules/settings/state/appearanceThemeDisplay";
import type { AppearanceTheme } from "@/modules/settings/models/settings.ts";

class AppearanceThemeState {
  apply(theme: AppearanceTheme): void {
    appearanceThemeDisplay.show(theme);
    this.remember(theme);
  }

  /**
   * The choice this device last applied, or "system" when nothing is cached.
   *
   * The web bootstrap script in index.html paints the first frame from this
   * same key, so anything that renders before the server's settings arrive has
   * to start here too. Falling back to the built-in default instead would
   * repaint a light-theme user's app in dark for the length of the round-trip.
   */
  remembered(): AppearanceTheme {
    const stored = browserStorageService.readString(STORAGE_KEYS.themeChoice);
    return VALID_APPEARANCE_THEMES.has(stored as AppearanceTheme)
      ? (stored as AppearanceTheme)
      : "system";
  }

  observeSystemChanges(theme: AppearanceTheme): (() => void) | undefined {
    return appearanceThemeDisplay.observeSystemChanges(theme, () =>
      this.apply("system"),
    );
  }

  // The real preference lives on the server, so the first paint would flash the
  // default theme on every load. Cache the choice locally.
  private remember(theme: AppearanceTheme): void {
    browserStorageService.writeString(STORAGE_KEYS.themeChoice, theme);
  }
}

export const appearanceThemeState = new AppearanceThemeState();
