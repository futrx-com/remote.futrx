// Light, dark, or whatever the device uses. public/theme.js applies it before the first paint.
export type Theme = "system" | "light" | "dark";

const device = window.matchMedia("(prefers-color-scheme: dark)");
let chosen: Theme = "system";

function apply() {
  const root = document.documentElement;
  root.dataset.theme = chosen === "dark" || (chosen === "system" && device.matches) ? "dark" : "light";
  // The phone's status bar takes the color of the page.
  const page = getComputedStyle(root).getPropertyValue("--page").trim();
  document.querySelectorAll('meta[name="theme-color"]').forEach((meta) => page && meta.setAttribute("content", page));
}

export function showTheme(theme: Theme) {
  chosen = theme;
  try {
    localStorage.setItem("theme", theme);
  } catch {
    // Private browsing: the first moment follows the device.
  }
  apply();
}

device.addEventListener("change", apply);
