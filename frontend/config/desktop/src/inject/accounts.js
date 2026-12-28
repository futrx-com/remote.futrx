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

  const ICONS = {
    check: "M20 6 9 17l-5-5",
    add: "M12 5v14M5 12h14",
    remove: "M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6",
  };
  const MAC = navigator.platform.startsWith("Mac");

  function element(name, className, text) {
    const made = document.createElement(name);
    if (className) made.className = className;
    if (text) made.textContent = text;
    return made;
  }

  function icon(name) {
    const space = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(space, "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("aria-hidden", "true");
    const path = document.createElementNS(space, "path");
    path.setAttribute("d", ICONS[name]);
    svg.append(path);
    return svg;
  }

  let list;
  function close() {
    list?.remove();
    list = undefined;
    removeEventListener("pointerdown", outside, true);
    removeEventListener("keydown", keys, true);
  }
  function outside(event) {
    if (!list.contains(event.target)) close();
  }
  function keys(event) {
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (event.key !== "Escape" && !step) return;
    event.preventDefault();
    event.stopPropagation();
    if (!step) return close();
    const rows = [...list.querySelectorAll("button")];
    const at = rows.indexOf(document.activeElement);
    rows[(at + step + rows.length) % rows.length].focus();
  }

  function row(className, command, values) {
    const button = element("button", className);
    button.type = "button";
    button.addEventListener("click", () => {
      // Closed first: this window may be hidden by what comes next.
      close();
      if (command) void invoke(command, values);
    });
    return button;
  }

  function accountRow(account, index) {
    const button = row(
      "remote-account",
      account.current ? null : "switch_account",
      { id: account.id },
    );
    button.setAttribute("role", "menuitemradio");
    button.setAttribute("aria-checked", String(account.current));
    const name = account.email || account.server;
    button.title = `${name} \u2014 ${account.server}`;
    const text = element("span", "remote-account-text");
    text.append(element("span", "", name));
    if (account.email) {
      text.append(element("span", "remote-account-server", account.server));
    }
    const end = element("span", "remote-account-end");
    if (account.current) end.append(icon("check"));
    if (index < 9) {
      end.append(
        element("span", "", `${MAC ? "\u2318" : "Ctrl+"}${index + 1}`),
      );
    }
    button.append(
      element("span", "remote-account-avatar", name[0].toUpperCase()),
      text,
      end,
    );
    return button;
  }

  function actionRow(className, sign, label, command) {
    const button = row(`remote-account-action ${className}`, command);
    button.setAttribute("role", "menuitem");
    button.append(icon(sign), element("span", "", label));
    return button;
  }

  // Where to draw the list: in place of the account menu it was opened from.
  // Without one, above the page's account button, or else in the middle.
  function place(menu) {
    if (menu) {
      list.style.left = `${menu.left}px`;
      list.style.width = `${menu.width}px`;
      list.style.bottom = `${innerHeight - menu.bottom}px`;
      return;
    }
    const button = [
      ...document.querySelectorAll('button[aria-label^="Account menu"]'),
    ]
      .map((found) => found.getBoundingClientRect())
      .find((rect) => rect.width && rect.right > 0 && rect.left < innerWidth);
    list.style.left = button
      ? `${Math.max(8, Math.min(button.left, innerWidth - 308))}px`
      : "max(8px, calc(50% - 150px))";
    if (button) list.style.bottom = `${innerHeight - button.top + 8}px`;
    else list.style.top = "25vh";
  }

  async function show(menu) {
    const accounts = await invoke("list_accounts");
    close();
    list = element("div", "remote-accounts");
    list.setAttribute("role", "menu");
    list.setAttribute("aria-label", "Accounts");
    list.append(
      element("div", "remote-accounts-title", "Accounts"),
      ...accounts.map(accountRow),
      element("div", "remote-accounts-line"),
      actionRow("", "add", "Add account\u2026", "add_account"),
      actionRow(
        "remote-account-remove",
        "remove",
        "Remove this account\u2026",
        "remove_account",
      ),
    );
    place(menu);
    document.body.append(list);
    addEventListener("pointerdown", outside, true);
    addEventListener("keydown", keys, true);
    list.querySelector('[aria-checked="true"]')?.focus();
  }
  // The shell opens it too, for a page's own "Switch account".
  window.__remoteAccounts = (menu) => void show(menu);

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
      // Read before the menu goes, so that the list can take its place.
      const at = menu.getBoundingClientRect();
      menu.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
      );
      // After the page's menu has closed, so that it does not close the list.
      setTimeout(window.__remoteAccounts, 50, at);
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
    const style = document.createElement("style");
    style.textContent = ACCOUNTS_CSS;
    document.head.append(style);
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
