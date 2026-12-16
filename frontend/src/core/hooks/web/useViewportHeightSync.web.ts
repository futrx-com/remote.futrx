import { useLayoutEffect } from "preact/hooks";
import { VIEWPORT_FOCUS_SETTLE_DELAY_MS } from "@/core/constants/web/viewport.web.ts";
import { viewportHeightService } from "@/core/services/web/viewportHeightService.web.ts";

/** Keeps the app-shell CSS variables aligned with a keyboard-covered viewport. */
export function useViewportHeightSync(): void {
  useLayoutEffect(() => {
    let frame = 0;
    const focusTimers = new Set<number>();
    const observedVisualViewport = window.visualViewport;

    // A standalone phone may already leave space outside the web view.
    // Use this only to reduce composer spacing, never to extend the shell.
    const syncScreenHeight = () => {
      document.documentElement.style.setProperty(
        "--device-screen-height",
        `${window.screen.height}px`,
      );
    };

    const inputFocused = () => {
      const active = document.activeElement;
      const tag = active?.tagName.toLowerCase();
      return (
        tag === "input" ||
        tag === "textarea" ||
        active?.getAttribute("contenteditable") === "true"
      );
    };

    const sync = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const html = document.documentElement;
        const visualViewport = window.visualViewport;
        const override = viewportHeightService.keyboardOverride({
          layoutHeight: html.clientHeight,
          visual: visualViewport
            ? {
                height: visualViewport.height,
                offsetTop: visualViewport.offsetTop,
              }
            : null,
          inputFocused: inputFocused(),
        });

        if (!override) {
          html.style.removeProperty("--app-height");
          html.style.removeProperty("--app-offset-top");
          return;
        }
        html.style.setProperty("--app-height", `${override.height}px`);
        html.style.setProperty("--app-offset-top", `${override.offsetTop}px`);
      });
    };

    const syncAfterFocusSettles = () => {
      const timer = window.setTimeout(() => {
        focusTimers.delete(timer);
        sync();
      }, VIEWPORT_FOCUS_SETTLE_DELAY_MS);
      focusTimers.add(timer);
    };

    syncScreenHeight();
    sync();
    window.addEventListener("resize", syncScreenHeight);
    window.addEventListener("resize", sync);
    window.addEventListener("orientationchange", sync);
    window.addEventListener("focusin", sync);
    window.addEventListener("focusout", syncAfterFocusSettles);
    observedVisualViewport?.addEventListener("resize", sync);
    observedVisualViewport?.addEventListener("scroll", sync);

    return () => {
      cancelAnimationFrame(frame);
      for (const timer of focusTimers) window.clearTimeout(timer);
      document.documentElement.style.removeProperty("--app-height");
      document.documentElement.style.removeProperty("--app-offset-top");
      document.documentElement.style.removeProperty("--device-screen-height");
      window.removeEventListener("resize", syncScreenHeight);
      window.removeEventListener("resize", sync);
      window.removeEventListener("orientationchange", sync);
      window.removeEventListener("focusin", sync);
      window.removeEventListener("focusout", syncAfterFocusSettles);
      observedVisualViewport?.removeEventListener("resize", sync);
      observedVisualViewport?.removeEventListener("scroll", sync);
    };
  }, []);
}
