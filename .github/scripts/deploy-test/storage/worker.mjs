import { createRemoteJWKSet, jwtVerify } from "jose";

const issuer = "https://token.actions.githubusercontent.com";
const keys = createRemoteJWKSet(new URL(issuer + "/.well-known/jwks"));
const repository = "futrx-com/remote.futrx";
const lifetime = 14 * 86400 * 1000;

// Limit each job to 50 numbered PNGs per viewport, scoped to its own attempt.
const route =
  /^\/([1-9]\d{0,19})\/([1-9]\d{0,4})\/(desktop|phone)\/[0-4]\d\.png$/;

export function allowed(claims, run, attempt) {
  if (
    claims.repository !== repository ||
    claims.repository_id !== "1252564641" ||
    claims.repository_owner_id !== "55517533" ||
    claims.repository_visibility !== "public" ||
    claims.run_id !== run ||
    claims.run_attempt !== attempt
  )
    return false;

  const workflow = repository + "/.github/workflows/";
  if (claims.event_name === "workflow_run") {
    return (
      claims.ref === "refs/heads/qa" &&
      claims.workflow_ref === workflow + "deploy-report.yml@refs/heads/qa"
    );
  }
  return (
    claims.event_name === "pull_request" &&
    /^refs\/pull\/[1-9]\d*\/merge$/.test(claims.ref) &&
    claims.workflow_ref === workflow + "deploy-test.yml@" + claims.ref
  );
}

function isScreenshot(data, view) {
  if (data.byteLength < 33) return false;
  const header = new DataView(data);
  const [width, height] = view === "desktop" ? [1440, 900] : [780, 1688];
  return (
    header.getUint32(0) === 0x89504e47 &&
    header.getUint32(4) === 0x0d0a1a0a &&
    header.getUint32(8) === 13 &&
    header.getUint32(12) === 0x49484452 && // IHDR
    header.getUint32(16) === width &&
    header.getUint32(20) === height
  );
}

async function upload(request, bucket, key, [, run, attempt, view]) {
  const token = /^Bearer (\S+)$/.exec(
    request.headers.get("authorization"),
  )?.[1];
  if (!token) return new Response(null, { status: 401 });
  try {
    const { payload } = await jwtVerify(token, keys, {
      issuer,
      audience: "https://screenshots.remote.futrx.com",
      algorithms: ["RS256"],
      requiredClaims: ["exp", "iat"],
      maxTokenAge: "10m",
      clockTolerance: 5,
    });
    if (!allowed(payload, run, attempt))
      return new Response(null, { status: 403 });
  } catch {
    return new Response(null, { status: 401 });
  }
  const size = Number(request.headers.get("content-length"));
  if (!size || size > 2 * 1024 * 1024)
    return new Response(null, { status: 413 });
  const image = await request.arrayBuffer();
  if (size !== image.byteLength || !isScreenshot(image, view))
    return new Response(null, { status: 415 });
  const saved = await bucket.put(key, image, {
    onlyIf: { etagDoesNotMatch: "*" },
    httpMetadata: { contentType: "image/png" },
  });
  return new Response(null, { status: saved ? 201 : 412 });
}

export default {
  async fetch(request, env) {
    const path = new URL(request.url).pathname;
    const match = route.exec(path);
    if (!match) return new Response(null, { status: 404 });
    const key = path.slice(1);
    if (request.method === "PUT") return upload(request, env.SHOTS, key, match);
    if (!["GET", "HEAD"].includes(request.method))
      return new Response(null, { status: 405 });
    const image =
      request.method === "HEAD"
        ? await env.SHOTS.head(key)
        : await env.SHOTS.get(key);
    // Lifecycle deletion can lag behind the 14-day cutoff.
    if (!image || Date.now() - image.uploaded.getTime() >= lifetime)
      return new Response(null, { status: 404 });
    return new Response(image.body ?? null, {
      headers: {
        "Content-Type": "image/png",
        "Content-Length": String(image.size),
        "X-Content-Type-Options": "nosniff",
        "Content-Security-Policy": "default-src 'none'; sandbox",
        "Cache-Control": "no-cache",
        ETag: image.httpEtag,
      },
    });
  },
};
