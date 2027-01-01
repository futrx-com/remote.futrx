// Serve the Expo export with a same-origin transport for browser previews.
// Only the configured Remote host receives requests. Never forward preview cookies.
const http = require("node:http");
const https = require("node:https");
const { createHash } = require("node:crypto");
const { join } = require("node:path");
const serve = require("serve-static");
const { WebSocketServer, WebSocket } = require("ws");
const files = serve(join(__dirname, "dist"), {
  index: "index.html",
  maxAge: 0,
});
const serverUrl = new URL(process.env.EXPO_PUBLIC_REMOTE_URL);
if (
  serverUrl.protocol !== "https:" ||
  serverUrl.href !== serverUrl.origin + "/"
)
  throw Error("Expected an HTTPS origin");
const previewPath = process.env.REMOTE_MOBILE_PREVIEW_PATH;
const prefix = "/remote-api/";
const scope =
  "rn_" + createHash("sha256").update(serverUrl.origin).digest("hex") + "_";
const allowed = new Set(["remote_session", "remote_2fa_pending"]);
function cookies(req) {
  return (req.headers.cookie || "")
    .split(/;\s*/)
    .filter(
      (pair) =>
        pair.startsWith(scope) &&
        allowed.has(pair.slice(scope.length).split("=")[0]),
    )
    .map((pair) => pair.slice(scope.length))
    .join("; ");
}
// Settings pages call these as well. They are the endpoints the app's own
// settings screens use, forwarded with the signed-in user's own session; the
// server still decides what that account may do. PUT and DELETE are allowed
// here and nowhere else.
const settingsPath =
  /^\/(?:auth\/2fa\/(?:verify|cancel)|api\/(?:me\/(?:settings|security(?:\/(?:password|preferences|alerts\/ack|2fa\/(?:enroll|confirm|disable|recovery-codes\/regenerate)))?)|usage\/(?:summary|records)|vault\/notice|agent-quota|push\/(?:config|subscriptions(?:\/status)?|test|presence)|server\/info|admin\/(?:usage\/(?:prices|rebuild)|audit(?:\/export)?|email(?:\/test)?|users(?:\/[^/?#]+(?:\/role)?)?|auth\/google|permissions\/(?:definitions|roles(?:\/[\w-]+)?|assignments|bindings)|update\/(?:status|check|apply|release-notes))|applications(?:\/(?:catalog(?:\/[\w-]+\/ui\/[^?#]+)?|ui|marketplace(?:\/[\w.-]+\/[\w.+-]+)?|installations|packages(?:\/[\w-]+)?|[\w-]+(?:\/(?:start|stop|credentials|port))?))?|projects\/[\w-]+(?:\/(?:start|stop|restart|container|limits|repair-network|apps|usage|secrets(?:\/[^/?#]+)?|vault(?:\/[^/?#]+)?|shares(?:\/[\w-]+)?|access(?:\/[^/?#]+)?|applications(?:\/installations|\/[\w-]+(?:\/(?:start|stop|credentials|port))?)?))?|agent-auth|[a-z0-9-]+\/(?:login\/(?:start|code|cancel|device|api-key)|accounts(?:\/[\w.-]+)?)))(?:\?[^#]*)?$/;
function route(req) {
  if (
    req.url === "/" &&
    (previewPath === "/settings" || previewPath === "/applications")
  ) {
    return res.writeHead(302, { Location: previewPath }).end();
  }
  if (!req.url.startsWith(prefix)) return null;
  const path = req.url.slice(prefix.length - 1);
  if (
    req.method === "POST" &&
    /^\/api\/(?:projects\/[\w-]+\/)?applications\/[\w-]+\/backend\/file$/.test(
      path,
    )
  )
    return path;
  if (
    req.method === "GET" &&
    /^\/tools\/(?:files--[a-z0-9-]+\/api\/(?:list|search)|browser-lab--[a-z0-9-]+\/api\/tabs)(?:\?[^#]*)?$/.test(
      path,
    )
  )
    return path;
  if (req.method === "GET" && /^\/api\/skills(?:\?[^#]*)?$/.test(path))
    return path;
  // Attached images and videos: read-only, with the user's own session.
  if (
    req.method === "GET" &&
    /^\/api\/chats\/[a-f0-9]+\/media-open\?path=[^#]+$/.test(path)
  )
    return path;
  if (
    req.method === "GET" &&
    /^\/api\/applications\/catalog\/[\w-]+\/ui\/(?:[\w%-]+\/)*[\w%.-]+\.(?:png|jpe?g|gif|webp|svg|avif)$/i.test(
      path,
    )
  )
    return path;
  if (settingsPath.test(path)) return path;
  if (
    !/^\/(?:auth\/(?:me|logout|local\/login|2fa\/(?:verify|cancel)|apple\/(?:start|poll))|api\/(?:chats(?:\/[a-f0-9]+(?:\/(?:transcript|read|unread|rewind|fork))?)?|projects(?:\/[\w-]+\/applications(?:\/[\w-]+\/(?:start|stop))?)?|server\/info|me\/settings|usage\/summary|push\/config|admin\/(?:users|permissions\/(?:roles|effective)|email|audit)|agent-auth|agent-capabilities|admin\/update\/(?:status|apply)|applications(?:\/(?:marketplace|ui|catalog|[\w-]+\/(?:start|stop)))?|uploads(?:\/[\w-]+)?)|ws\/(?:workspace|chat\/[a-f0-9]+|agent-auth\/[a-z0-9-]+))(?:\?[^#]*)?$/.test(
      path,
    )
  )
    return null;
  return path;
}
const app = http.createServer((req, res) => {
  if (
    req.url === "/" &&
    (previewPath === "/settings" || previewPath === "/applications")
  ) {
    return res.writeHead(302, { Location: previewPath }).end();
  }
  if (!req.url.startsWith(prefix))
    return files(req, res, () => {
      if (req.url === "/settings" || req.url === "/applications") {
        req.url = "/index.html";
        return files(req, res, () => res.writeHead(404).end());
      }
      res.writeHead(404).end();
    });
  const path = route(req);
  if (
    !path ||
    req.headers["sec-fetch-site"] !== "same-origin" ||
    !(
      ["GET", "POST", "PATCH"].includes(req.method) ||
      (["PUT", "DELETE"].includes(req.method) && settingsPath.test(path)) ||
      (req.method === "DELETE" && /^\/api\/chats\/[a-f0-9]+$/.test(path))
    )
  )
    return res.writeHead(403).end();
  const media = /\/media-open\?/.test(path);
  const headers = {
    cookie: cookies(req),
    origin: serverUrl.origin,
    accept: media ? "image/*,video/*" : "application/json",
  };
  if (media && req.headers.range) headers.range = req.headers.range;
  for (const key of [
    "content-type",
    "content-length",
    "tus-resumable",
    "upload-length",
    "upload-offset",
    "upload-metadata",
  ])
    if (req.headers[key]) headers[key] = req.headers[key];
  const tool = path.startsWith("/tools/");
  const target = new URL(serverUrl);
  let apiPath = path;
  if (tool) {
    const label = path.split("/")[2];
    target.hostname = label + "." + serverUrl.hostname;
    apiPath = path.slice(("/tools/" + label).length);
    headers.origin = target.origin;
  }
  const upstream = https.request(
    target.origin + apiPath,
    { method: req.method, headers, timeout: 30000 },
    (reply) => {
      res.setHeader("Cache-Control", "no-store");
      const type = reply.headers["content-type"]?.split(";")[0];
      const artwork =
        path.startsWith("/api/applications/catalog/") &&
        /^image\/(png|jpeg|gif|webp|svg\+xml|avif)$/.test(type);
      // Attached media passes through as itself, never as renderable markup.
      const attached =
        media &&
        /^(?:image\/(?:png|jpeg|gif|webp|avif)|video\/(?:mp4|webm|quicktime))$/.test(
          type,
        );
      res.setHeader(
        "Content-Type",
        artwork || attached ? type : "application/json",
      );
      if (attached)
        for (const key of ["content-range", "content-length", "accept-ranges"])
          if (reply.headers[key]) res.setHeader(key, reply.headers[key]);
      if (artwork || attached)
        res.setHeader("Content-Security-Policy", "default-src 'none'; sandbox");
      res.setHeader("X-Content-Type-Options", "nosniff");
      const saved = [];
      for (const raw of reply.headers["set-cookie"] || []) {
        const [pair, ...attrs] = raw.split(/;\s*/);
        if (!allowed.has(pair.split("=")[0])) continue;
        const age = attrs.find((attr) => /^max-age=-?\d+$/i.test(attr));
        saved.push(
          scope +
            pair +
            "; HttpOnly; Secure; SameSite=Strict; Path=" +
            prefix +
            (age ? "; " + age : ""),
        );
      }
      if (!tool && saved.length) res.setHeader("Set-Cookie", saved);
      if (path === "/auth/logout" && reply.statusCode === 302) {
        reply.resume();
        return res.writeHead(204).end();
      }
      if (reply.statusCode >= 300 && reply.statusCode < 400) {
        reply.resume();
        return res.writeHead(502).end();
      }
      if (reply.headers.location)
        res.setHeader(
          "Location",
          prefix.slice(0, -1) +
            new URL(reply.headers.location, serverUrl).pathname,
        );
      if (reply.headers["upload-offset"])
        res.setHeader("Upload-Offset", reply.headers["upload-offset"]);
      res.writeHead(reply.statusCode);
      reply.pipe(res);
    },
  );
  upstream.on("timeout", () => upstream.destroy());
  upstream.on("error", () => {
    if (!res.headersSent) res.writeHead(502);
    res.end();
  });
  req.pipe(upstream);
});
const sockets = new WebSocketServer({ noServer: true });
app.on("upgrade", (req, socket, head) => {
  const path = route(req);
  const host = req.headers.host;
  if (
    !path?.startsWith("/ws/") ||
    !host ||
    ![`https://${host}`, `http://${host}`].includes(req.headers.origin) ||
    !cookies(req)
  )
    return socket.destroy();
  const upstream = new WebSocket("wss://" + serverUrl.host + path, {
    origin: serverUrl.origin,
    headers: { cookie: cookies(req) },
    handshakeTimeout: 12000,
  });
  socket.on("close", () => upstream.terminate());
  upstream.on("error", () => socket.destroy());
  upstream.on("open", () => {
    if (socket.destroyed) return upstream.terminate();
    sockets.handleUpgrade(req, socket, head, (client) => {
      for (const [from, to] of [
        [upstream, client],
        [client, upstream],
      ]) {
        from.on("message", (data, binary) => {
          if (to.readyState === WebSocket.OPEN) to.send(data, { binary });
        });
        from.on("close", () => to.close());
        from.on("error", () => to.terminate());
      }
    });
  });
});
app.listen(Number(process.env.PORT || 4181), "0.0.0.0");
