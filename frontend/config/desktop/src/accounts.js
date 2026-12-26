(() => {
  // Only a server's page has an account.
  if (location.protocol === "tauri:" || location.hostname === "tauri.localhost")
    return;

  const MENU = '[role="menu"][aria-label^="Account menu"]';
  const invoke = (command, values) =>
    window.__TAURI_INTERNALS__.invoke(command, values);

  // Tells the app who is signed in here, to name the account in its menus.
  let waiting;
  async function report() {
    const status = await (await fetch("/auth/me")).json();
    if (!status.authenticated || !status.email) return;
    await invoke("account_email", { email: status.email });
    clearInterval(waiting);
  }
  const tryReport = () => void report().catch(() => {});

  // Adds "Switch account" to the page's account menu, on whatever version of
  // the web app the server runs.
  function extend(menu) {
    const items = [...menu.querySelectorAll('[role="menuitem"]')];
    const named = /^(Switch account|Change server)$/;
    if (!items.length || items.some((i) => named.test(i.textContent.trim())))
      return;
    const item = items[0].cloneNode(true);
    const text = [...item.querySelectorAll("span")].find((span) =>
      span.classList.contains("truncate"),
    );
    if (!text) return;
    text.textContent = "Switch account";
    item.querySelector("svg")?.parentElement.replaceChildren("\u21c4");
    text.nextElementSibling?.remove();
    item.addEventListener("click", () => {
      dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
      menu.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
      );
      // After the page's menu has closed: the app's menu holds the page still.
      setTimeout(() => void invoke("change_server"), 50);
    });
    // Above "Log out" and the line over it.
    const last = items[items.length - 1];
    const line = last.previousElementSibling;
    menu.insertBefore(
      item,
      line?.getAttribute("role") === "separator" ? line : last,
    );
  }

  addEventListener("DOMContentLoaded", () => {
    tryReport();
    waiting = setInterval(tryReport, 15000);
    // Menus are added straight to the body.
    new MutationObserver((changes) => {
      for (const change of changes) {
        for (const node of change.addedNodes) {
          if (node.matches?.(MENU)) extend(node);
        }
      }
    }).observe(document.body, { childList: true });
  });
})();
