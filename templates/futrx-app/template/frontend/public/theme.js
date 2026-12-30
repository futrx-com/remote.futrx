// Runs before the first paint, so the app never flashes in the wrong colors. core/state/theme.ts saves the choice.
(function () {
  var choice = "system";
  try {
    choice = localStorage.getItem("theme") || "system";
  } catch (error) {
    // Private browsing: follow the device.
  }
  var dark = choice === "dark" || (choice === "system" && matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.dataset.theme = dark ? "dark" : "light";
})();
