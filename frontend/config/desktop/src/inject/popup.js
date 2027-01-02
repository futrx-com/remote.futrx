(() => {
  // Only the server's page opens applications.
  if (location.protocol === "tauri:" || location.hostname === "tauri.localhost")
    return;

  // Closed pages stay loaded, so that reopening one is instant and nothing in
  // it is lost. The one unused longest goes first.
  const KEPT = 5;
  const open = window.open.bind(window);
  const pages = new Map();
  let layer;
  let stage;
  let title;
  let current;

  // An application's address: a host under the server's, or a launch path.
  function application(value) {
    let url;
    try {
      url = new URL(value, location.href);
    } catch {
      return null;
    }
    if (url.protocol !== location.protocol) return null;
    if (url.hostname.endsWith(`.${location.hostname}`)) return url;
    const launch =
      url.origin === location.origin && url.pathname.startsWith("/apps/");
    return launch ? url : null;
  }

  function button(label, sign, action) {
    const element = document.createElement("button");
    element.type = "button";
    element.title = label;
    element.setAttribute("aria-label", label);
    element.textContent = sign;
    element.addEventListener("click", action);
    return element;
  }

  function close() {
    layer.dataset.open = "false";
  }

  function build() {
    const style = document.createElement("style");
    style.textContent = POPUP_CSS;
    document.head.append(style);

    layer = document.createElement("div");
    layer.className = "app-popup";
    const panel = document.createElement("div");
    panel.className = "app-popup-panel";
    panel.setAttribute("role", "dialog");
    const bar = document.createElement("div");
    bar.className = "app-popup-bar";
    title = document.createElement("span");
    title.className = "app-popup-title";
    stage = document.createElement("div");
    stage.className = "app-popup-stage";
    bar.append(
      title,
      button("Reload", "\u21bb", () => {
        // Assigning the same address loads it again.
        current.src = current.src;
      }),
      button("Open in browser", "\u2197", () => {
        window.__TAURI_INTERNALS__.invoke("open_external", {
          url: current.src,
        });
      }),
      button("Close", "\u2715", close),
    );
    panel.append(bar, stage);
    layer.append(panel);
    layer.addEventListener("click", (event) => {
      if (event.target === layer) close();
    });
    document.body.append(layer);
  }

  function show(url) {
    if (!layer) build();
    let page = pages.get(url.href);
    if (!page) {
      page = document.createElement("iframe");
      page.allow = "clipboard-read; clipboard-write; fullscreen";
      page.src = url.href;
      stage.append(page);
    }
    // Most recently used last. The element never moves: that would reload it.
    pages.delete(url.href);
    pages.set(url.href, page);
    for (const [address, other] of pages) {
      if (pages.size <= KEPT) break;
      other.remove();
      pages.delete(address);
    }
    for (const other of pages.values()) other.dataset.active = "false";
    page.dataset.active = "true";
    current = page;
    title.textContent = url.host;
    layer.dataset.open = "true";
    page.focus();
  }

  // For code that opens an empty window first and gives it the address after.
  function later() {
    let used = false;
    const go = (value) => {
      if (used) return;
      used = true;
      const url = application(value);
      if (url) show(url);
      else open(String(value), "_blank", "noopener");
    };
    const place = {
      replace: go,
      assign: go,
      set href(value) {
        go(value);
      },
    };
    return {
      opener: null,
      closed: false,
      focus() {},
      close() {
        used = true;
      },
      get location() {
        return place;
      },
      set location(value) {
        go(value);
      },
    };
  }

  window.open = (value, target, features) => {
    if (["_self", "_parent", "_top"].includes(target)) {
      return open(value, target, features);
    }
    if (!value || value === "about:blank") return later();
    const url = application(value);
    if (!url) return open(value, target, features);
    show(url);
    return null;
  };

  // After the page's own handlers, which may claim a link first.
  addEventListener("click", (event) => {
    if (event.defaultPrevented || event.button !== 0) return;
    const link = event.target.closest?.('a[target="_blank"]');
    if (!link || link.hasAttribute("download")) return;
    const url = application(link.href);
    if (!url) return;
    event.preventDefault();
    show(url);
  });

  addEventListener("keydown", (event) => {
    if (event.key === "Escape" && layer?.dataset.open === "true") close();
  });
})();
