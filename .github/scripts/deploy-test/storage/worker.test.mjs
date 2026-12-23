import test from "node:test";
import assert from "node:assert/strict";
import { exportJWK, generateKeyPair, SignJWT } from "jose";
import worker, { allowed } from "./worker.mjs";

const origin = "https://screenshots.remote.futrx.com";
const url = origin + "/99/2/desktop/05.png";
const claims = {
  repository: "futrx-com/remote.futrx",
  repository_id: "1252564641",
  repository_owner_id: "55517533",
  repository_visibility: "public",
  event_name: "pull_request",
  ref: "refs/pull/42/merge",
  workflow_ref:
    "futrx-com/remote.futrx/.github/workflows/deploy-test.yml@refs/pull/42/merge",
  run_id: "99",
  run_attempt: "2",
};

test("only this public repo's deploy test can write its own run and attempt", () => {
  assert.ok(allowed(claims, "99", "2"));
  for (const key of Object.keys(claims)) {
    assert.equal(allowed({ ...claims, [key]: "other" }, "99", "2"), false, key);
  }
});

test("the fork reporter can only upload from qa with its own run and attempt", () => {
  const reporter = {
    ...claims,
    ref: "refs/heads/qa",
    event_name: "workflow_run",
    workflow_ref:
      claims.repository + "/.github/workflows/deploy-report.yml@refs/heads/qa",
  };
  assert.ok(allowed(reporter, "99", "2"));
  assert.equal(allowed(reporter, "100", "2"), false);
  assert.equal(allowed(reporter, "99", "1"), false);
  for (const change of [
    { event_name: "pull_request" },
    {
      ref: "refs/heads/other",
      workflow_ref: reporter.workflow_ref.replace(/qa$/, "other"),
    },
    {
      workflow_ref: reporter.workflow_ref.replace(
        "deploy-report",
        "deploy-test",
      ),
    },
    { repository_visibility: "private" },
    { repository_id: "1" },
  ]) {
    assert.equal(allowed({ ...reporter, ...change }, "99", "2"), false);
  }
});

test("validate the job identity and screenshot before writing to R2", async (t) => {
  const { privateKey, publicKey } = await generateKeyPair("RS256");
  const issuer = "https://token.actions.githubusercontent.com";
  const token = await new SignJWT(claims)
    .setProtectedHeader({ alg: "RS256" })
    .setIssuer(issuer)
    .setAudience(origin)
    .setIssuedAt()
    .setExpirationTime("5m")
    .sign(privateKey);
  t.mock.method(globalThis, "fetch", async (uri) => {
    assert.equal(String(uri), issuer + "/.well-known/jwks");
    return Response.json({ keys: [await exportJWK(publicKey)] });
  });
  const image = Buffer.alloc(33);
  image.write("89504e470d0a1a0a0000000d49484452000005a000000384", 0, "hex");
  const put = t.mock.fn(() => ({}));
  async function send(target, credential, body = image) {
    const req = new Request(target, {
      method: "PUT",
      body,
      headers: {
        authorization: "Bearer " + credential,
        "content-length": String(body.length),
      },
    });
    return (await worker.fetch(req, { SHOTS: { put } })).status;
  }
  assert.equal(await send(url, "invalid"), 401);
  assert.equal(await send(url.replace("/99/", "/100/"), token), 403);
  assert.equal(await send(url, token, Buffer.from("not a screenshot")), 415);
  assert.equal(await send(url.replace("desktop", "phone"), token), 415);
  assert.equal(await send(url, token), 201);
  assert.equal(put.mock.callCount(), 1);
  const [key, , options] = put.mock.calls[0].arguments;
  assert.equal(key, "99/2/desktop/05.png");
  assert.deepEqual(options.onlyIf, { etagDoesNotMatch: "*" });
});

test("only numbered, unexpired screenshots are served", async () => {
  const image = {
    body: "png",
    size: 3,
    uploaded: new Date(),
    httpEtag: '"etag"',
  };
  const env = { SHOTS: { get: () => image } };
  const get = (target) => worker.fetch(new Request(target), env);
  assert.equal((await get(origin + "/99/2/logs/remote.log")).status, 404);
  assert.equal((await get(origin + "/99/2/stopped-here.png")).status, 404);
  const result = await get(url);
  assert.equal(result.headers.get("content-type"), "image/png");
  assert.equal(await result.text(), "png");
  image.uploaded = new Date(Date.now() - 14 * 86400 * 1000);
  assert.equal((await get(url)).status, 404);
});
