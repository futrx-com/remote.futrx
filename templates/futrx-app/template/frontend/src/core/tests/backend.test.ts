import assert from "node:assert/strict";
import { test } from "node:test";

import { remote } from "#core/transport/request.ts";

test("the packaged app calls its own host with the current session", async (t) => {
  const requests: { url: string; options: RequestInit }[] = [];
  t.mock.method(globalThis, "fetch", async (url: string, options: RequestInit) => {
    requests.push({ url, options });
    if (url.endsWith("/denied")) return Response.json({ error: "Access denied" }, { status: 403 });
    return Response.json({ ok: true });
  });
  const result = await remote.backend.call("mail/list", { body: { page: 1 }, query: { q: "a b", empty: undefined } });
  assert.deepEqual(result, { ok: true });
  const { url, options } = requests[0]!;
  assert.equal(url, "/_remote/backend/mail/list?q=a+b");
  assert.equal(options.body, '{"page":1}');
  assert.equal(options.method, "POST");
  assert.equal(options.credentials, "same-origin");
  assert.equal(options.cache, "no-store");
  assert.equal(options.redirect, "error");
  assert.equal(new Headers(options.headers).get("X-Remote-Backend"), "1");
  assert.equal(new Headers(options.headers).get("Content-Type"), "application/json");
  assert.equal((await remote.backend.fetch("file")).status, 200);
  assert.equal(requests[1]!.options.method, "GET");
  await assert.rejects(remote.backend.call("denied"), /Access denied/);
  for (const bad of ["/api", "../login", "x/../y", "//example.com"]) assert.throws(() => remote.backend.url(bad));
});
