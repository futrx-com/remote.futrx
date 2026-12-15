const https = require("node:https");
const dns = require("node:dns");
const { createHash } = require("node:crypto");
const ipaddr = require("ipaddr.js");

const paths = new Set([
  "/auth/me",
  "/auth/apple/start",
  "/auth/apple/poll",
  "/auth/local/login",
  "/auth/2fa/verify",
  "/auth/2fa/cancel",
]);
const names = ["remote_session", "remote_2fa_pending"];

// Resolve once and connect to that public address while retaining TLS hostname verification.
function publicLookup(host, options, done) {
  dns.lookup(host, { all: true }, (error, addresses) => {
    if (error) return done(error);
    const allowed = addresses.filter(
      ({ address }) => ipaddr.process(address).range() === "unicast",
    );
    if (!allowed.length) return done(new Error("Public address required"));
    if (options.all) return done(null, allowed);
    done(null, allowed[0].address, allowed[0].family);
  });
}

async function readJson(stream) {
  const chunks = [];
  let size = 0;
  for await (const chunk of stream) {
    size += chunk.length;
    if (size > 32768) throw new Error("Message too large");
    chunks.push(chunk);
  }
  return JSON.parse(Buffer.concat(chunks).toString() || "{}");
}

function requestAuth(server, path, body, cookie) {
  return new Promise((resolve, reject) => {
    const headers = { Accept: "application/json" };
    if (cookie) headers.Cookie = cookie;
    if (body) headers["Content-Type"] = "application/json";
    const request = https.request(
      new URL(path, server),
      {
        method: path === "/auth/me" ? "GET" : "POST",
        agent: false,
        // A self-hosted preview may resolve its own Remote origin privately.
        lookup:
          server.origin === process.env.REMOTE_MOBILE_TRUSTED_ORIGIN
            ? dns.lookup
            : publicLookup,
        signal: AbortSignal.timeout(12000),
        headers,
      },
      resolve,
    );
    request.on("error", reject);
    request.end(body);
  });
}

async function authRelay(req, res) {
  res.setHeader("Cache-Control", "no-store");
  res.setHeader("Content-Type", "application/json");
  function fail(status, error) {
    res.writeHead(status);
    res.end(JSON.stringify({ error }));
  }
  if (
    req.method !== "POST" ||
    req.headers["content-type"] !== "application/json" ||
    req.headers["sec-fetch-site"] !== "same-origin"
  ) {
    return fail(403, "Use the Expo login page.");
  }
  try {
    const { origin, path, body } = await readJson(req);
    const server = new URL(origin);
    const host = server.hostname.replace(/^\[|\]$/g, "");
    if (
      server.protocol !== "https:" ||
      server.origin !== origin ||
      !paths.has(path) ||
      (ipaddr.isValid(host) && ipaddr.process(host).range() !== "unicast")
    ) {
      return fail(400, "Use a public HTTPS Remote server.");
    }

    // Isolate each server's cookies and never forward the preview's own cookies.
    const scope = createHash("sha256").update(origin).digest("hex");
    const cookies = (req.headers.cookie || "").split(/;\s*/);
    const outgoing = [];
    for (const name of names) {
      const prefix = scope + "_" + name + "=";
      const match = cookies.find((value) => value.startsWith(prefix));
      if (match) outgoing.push(name + "=" + match.slice(prefix.length));
    }
    const response = await requestAuth(
      server,
      path,
      JSON.stringify(body),
      outgoing.join("; "),
    );
    if (
      (response.statusCode >= 300 && response.statusCode < 400) ||
      !response.headers["content-type"]?.startsWith("application/json")
    ) {
      response.destroy();
      return fail(
        502,
        "Check the Remote URL. The server did not return an API response.",
      );
    }
    const result = await readJson(response);
    const saved = [];
    for (const raw of response.headers["set-cookie"] || []) {
      const [pair, ...attributes] = raw.split(/;\s*/);
      if (!names.includes(pair.split("=")[0])) continue;
      const age = attributes.find((value) => /^max-age=-?\d+$/i.test(value));
      saved.push(
        scope +
          "_" +
          pair +
          "; HttpOnly; Secure; SameSite=Strict; Path=/remote-auth" +
          (age ? "; " + age : ""),
      );
    }
    if (saved.length) res.setHeader("Set-Cookie", saved);
    res.writeHead(response.statusCode);
    res.end(JSON.stringify(result));
  } catch {
    fail(
      502,
      "Could not reach the Remote API. Check the server address and try again.",
    );
  }
}

module.exports = authRelay;
