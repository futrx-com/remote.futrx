export const initializeTheme = () => {
  const root = document.documentElement;
  const buttons = document.querySelectorAll("[data-mode]");
  const sync = () => {
    const theme = root.dataset.theme;
    document.querySelector('meta[name="theme-color"]').content = theme === "dark" ? "#090c12" : "#ffffff";
    buttons.forEach(button => button.setAttribute("aria-pressed", String(button.dataset.mode === theme)));
  };
  sync();
  buttons.forEach(button => button.addEventListener("click", () => {
    root.dataset.theme = button.dataset.mode;
    const url = new URL(location.href);
    if (url.searchParams.has("theme")) {
      url.searchParams.set("theme", root.dataset.theme);
      history.replaceState(null, "", url);
    }
    try { localStorage.setItem("docs-theme", root.dataset.theme); } catch {}
    sync();
  }));
};
