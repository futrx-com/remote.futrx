import { SYSTEM_LIGHT_MEDIA_QUERY } from "@/modules/settings/constants/settings.ts";
import type { AppearanceTheme } from "@/modules/settings/models/settings.ts";

/** Paints the theme on the page, and follows the OS when the choice is "system". */
class AppearanceThemeDisplay {
  show(theme: AppearanceTheme): void {
    if (typeof document === "undefined") return;
    const resolved = this.resolve(theme);
    const root = document.documentElement;
    root.dataset.theme = resolved;
    root.dataset.themeChoice = theme;
    root.classList.toggle("light", resolved === "light");
    root.classList.toggle("dark", resolved === "dark");
    root.style.colorScheme = resolved;
    this.syncBrowserChrome();
  }

  // Keep the mobile browser/PWA chrome on the same ground as the app frame.
  private syncBrowserChrome(): void {
    const meta = document.querySelector<HTMLMetaElement>(
      'meta[name="theme-color"]',
    );
    if (!meta) return;
    const ground = getComputedStyle(document.documentElement)
      .getPropertyValue(
        window.matchMedia("(max-width: 767px)").matches
          ? "--bg-canvas-rgb"
          : "--bg-app-rgb",
      )
      .trim();
    if (ground) meta.content = `rgb(${ground})`;
  }

  observeSystemChanges(
    theme: AppearanceTheme,
    onChange: () => void,
  ): (() => void) | undefined {
    if (theme !== "system" || typeof window === "undefined") return;
    const query = window.matchMedia(SYSTEM_LIGHT_MEDIA_QUERY);
    query.addEventListener("change", onChange);
    return () => query.removeEventListener("change", onChange);
  }

  private resolve(theme: AppearanceTheme): "dark" | "light" {
    if (theme === "light" || theme === "dark") return theme;
    if (typeof window === "undefined") return "dark";
    return window.matchMedia(SYSTEM_LIGHT_MEDIA_QUERY).matches
      ? "light"
      : "dark";
  }
}

export const appearanceThemeDisplay = new AppearanceThemeDisplay();
