// Opens the app without a connection, shows the last saved answers, and receives notifications. build/pwa.ts fills in the values.
const BUILD = "%BUILD%";
const FILES = "%FILES%";
const ICON = "%ICON%";
const NAME = "%NAME%";
const APP = `app-${BUILD}`;
const DATA = "data"; // Answers from the server, kept across updates. Settings can clear them.
const SLOW = 4000; // With a weak signal, saved data shows after this long.

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(APP)
      .then((cache) => Promise.all(["/", ...FILES].map((file) => keep(cache, file))))
      .then(() => self.skipWaiting())
  );
});

async function keep(cache, file) {
  const response = await fetch(file, { cache: "no-cache" });
  if (!response.ok || response.redirected) {
    throw new Error(`${file} could not be saved.`);
  }
  await cache.put(file, response);
}

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((names) => Promise.all(names.filter((name) => name.startsWith("app-") && name !== APP).map((name) => caches.delete(name))))
      .then(() => self.clients.claim())
  );
});

self.addEventListener("fetch", (event) => {
  const { request } = event;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) {
    return;
  }
  if (request.method !== "GET" || request.headers.get("accept") === "text/event-stream") {
    return; // A stream never ends, so there is nothing to keep.
  }
  if (request.mode === "navigate") {
    if (!url.pathname.startsWith("/api/") && url.pathname !== "/healthz") {
      event.respondWith(page(request));
    }
  } else if (url.pathname.startsWith("/api/")) {
    event.respondWith(data(event));
  } else if (FILES.includes(url.pathname) || url.pathname.startsWith("/assets/")) {
    event.respondWith(file(request, url.pathname));
  }
});

// The network comes first, so updates and Remote's sign-in page always get through.
async function page(request) {
  try {
    return await withLimit(fetch(request));
  } catch {
    return (await caches.match("/", { cacheName: APP })) ?? Response.error();
  }
}

async function file(request, name) {
  return (await caches.match(name, { cacheName: APP })) ?? fetch(request);
}

async function data(event) {
  const { request } = event;
  const cache = await caches.open(DATA);
  const network = fetch(request).then(async (response) => {
    if (response.ok && response.type === "basic" && !response.headers.get("cache-control")?.includes("no-store") && response.headers.get("content-type")?.includes("json")) {
      const headers = new Headers(response.headers);
      headers.set("x-saved-at", new Date().toISOString());
      headers.delete("content-encoding");
      headers.delete("content-length");
      await cache.put(request.url, new Response(await response.clone().blob(), { headers }));
    }
    return response;
  });
  const saved = await cache.match(request.url);
  if (!saved) {
    return network;
  }
  event.waitUntil(network.catch(() => {}));
  return withLimit(network).catch(() => saved);
}

function withLimit(promise) {
  let timer;
  const late = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error("slow")), SLOW);
  });
  return Promise.race([promise, late]).finally(() => clearTimeout(timer));
}

// Phones require that every push shows something.
self.addEventListener("push", (event) => {
  let message = {};
  try {
    message = event.data.json();
  } catch {
    // Shown without details below.
  }
  const { title = NAME, body = "Open the app to see what's new.", url = "/", tag = "app", count } = message;
  const badge = ICON.replace("icon-192", "badge");
  event.waitUntil(
    Promise.all([
      self.registration.showNotification(title, { body, tag, renotify: true, icon: ICON, badge, data: { url } }),
      count === undefined ? null : self.navigator.setAppBadge?.(count).catch(() => {})
    ])
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const url = event.notification.data?.url ?? "/";
  event.waitUntil(
    (async () => {
      const [open] = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
      if (open) {
        open.postMessage({ open: url });
        return open.focus().catch(() => self.clients.openWindow(url));
      }
      return self.clients.openWindow(url);
    })()
  );
});
