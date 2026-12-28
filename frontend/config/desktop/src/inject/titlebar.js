(() => {
  // Where the window may be dragged from. Tauri leaves buttons, links and
  // fields inside these alone.
  const HANDLES =
    ".top-chrome, .codex-sidebar > header, .sidebar-rail, .settings-sidebar";

  // Marked as the press arrives, ahead of Tauri's own listener, so that
  // nothing has to watch the page change.
  addEventListener(
    "mousedown",
    (event) => {
      event.target
        .closest?.(HANDLES)
        ?.setAttribute("data-tauri-drag-region", "deep");
    },
    true,
  );

  addEventListener("DOMContentLoaded", () => {
    document.documentElement.dataset.titlebar = "overlay";
    const style = document.createElement("style");
    style.textContent = TITLEBAR_CSS;
    document.head.append(style);
    // For pages with no header, such as sign-in.
    const strip = document.createElement("div");
    strip.setAttribute("data-tauri-drag-region", "");
    strip.style.cssText =
      "position:fixed;top:0;left:0;right:0;height:10px;z-index:2147483647";
    document.body.append(strip);
  });
})();
