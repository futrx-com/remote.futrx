(() => {
  // The bundled connect screen draws its own. This is for the server's page.
  if (location.protocol === "tauri:" || location.hostname === "tauri.localhost")
    return;

  // Something a person can use: the sidebar, a form or the settings page. The
  // loading screens have none of them.
  const READY =
    '#root a[aria-label="Remote chat home"], #root form, #root .settings-page';
  // A quick server should not turn the logo into a flash.
  const SHORTEST = 1000;
  // A page with none of these must not stay covered.
  const LONGEST = 6000;

  addEventListener("DOMContentLoaded", () => {
    const style = document.createElement("style");
    style.textContent = SPLASH_CSS;
    document.head.append(style);
    const splash = document.createElement("div");
    splash.className = "boot-splash";
    splash.setAttribute("data-tauri-drag-region", "");
    const mark = document.createElement("img");
    mark.src = "/brand-mark.png";
    mark.alt = "";
    splash.append(mark);
    document.body.append(splash);

    const started = Date.now();
    const timer = setInterval(() => {
      const shown = Date.now() - started;
      if (shown < SHORTEST) return;
      if (!document.querySelector(READY) && shown < LONGEST) return;
      clearInterval(timer);
      splash.dataset.done = "true";
      setTimeout(() => splash.remove(), 400);
    }, 100);
  });
})();
