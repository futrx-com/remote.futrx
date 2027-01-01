import assert from "node:assert/strict";
import { beforeEach, onTestFinished, test } from "vitest";
import type { AccountLimitResets } from "@/modules/usage/models/limitResets.ts";
import { limitResetStore } from "@/modules/usage/state/limitResetStore.ts";

const work: AccountLimitResets = {
  provider: "codex",
  accountId: "work",
  available: 2,
};
const request = { provider: "codex", accountId: "work", attemptId: "one" };

/** Answers each request in turn and records them. */
function serve(...answers: Array<() => Response | Promise<Response>>) {
  const requests: string[] = [];
  const originalFetch = globalThis.fetch;
  onTestFinished(() => {
    globalThis.fetch = originalFetch;
  });
  globalThis.fetch = async (url, init) => {
    requests.push(
      `${init?.method ?? "GET"} ${String(url)}${init?.body ? ` ${String(init.body)}` : ""}`,
    );
    const answer = answers.shift();
    if (!answer) throw new Error("unexpected request");
    return answer();
  };
  return requests;
}

const listed = (available: number) => () =>
  Response.json({ accounts: [{ ...work, available }] });
const available = () =>
  limitResetStore.getState().accounts.map((account) => account.available);

beforeEach(() => limitResetStore.setState({ accounts: [] }));

test("a failed check keeps the last answer", async () => {
  const requests = serve(
    listed(2),
    () => Response.json({ error: "unavailable" }, { status: 503 }),
    listed(1),
  );
  const { load, lastCheck } = limitResetStore.getState();
  await load();
  assert.ok(lastCheck.current);
  await load();
  assert.deepEqual(available(), [2]);
  await load();
  assert.deepEqual(available(), [1]);
  assert.equal(requests[0], "GET /api/agent-limit-resets");
});

test("using a reset files what is left", async () => {
  const requests = serve(() =>
    Response.json({ outcome: "reset", accounts: [{ ...work, available: 1 }] }),
  );
  assert.equal(await limitResetStore.getState().use(request), "reset");
  assert.deepEqual(available(), [1]);
  assert.deepEqual(requests, [
    `POST /api/agent-limit-resets ${JSON.stringify(request)}`,
  ]);
});

test("an unconfirmed reset is reported and the resets are read again", async () => {
  const requests = serve(
    () => Response.json({ error: "not confirmed" }, { status: 502 }),
    listed(1),
  );
  await assert.rejects(limitResetStore.getState().use(request), {
    message: "not confirmed",
  });
  await new Promise((resolve) => setTimeout(resolve, 10));
  assert.equal(requests.length, 2);
  assert.deepEqual(available(), [1]);
});

test("a check that began before a reset cannot bring the reset back", async () => {
  let answerCheck = (_: Response) => {};
  serve(
    () => new Promise((resolve) => (answerCheck = resolve)),
    () =>
      Response.json({
        outcome: "reset",
        accounts: [{ ...work, available: 1 }],
      }),
  );
  const { load, use } = limitResetStore.getState();
  const check = load();
  await use(request);
  answerCheck(listed(2)());
  await check;
  assert.deepEqual(available(), [1]);
});
