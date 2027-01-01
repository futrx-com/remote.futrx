import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

const saved = new Map<string, string>();
const storage = new Proxy({}, { ownKeys: () => [...saved.keys()], getOwnPropertyDescriptor: () => ({ enumerable: true, configurable: true }), get: (_, name) => ({ getItem: (key: string) => saved.get(key) ?? null, setItem: (key: string, value: string) => saved.set(key, value), removeItem: (key: string) => saved.delete(key) })[name as string] });
Object.defineProperty(globalThis, "localStorage", { value: storage, configurable: true });

const received: { id: string; name: string }[] = [];
let server: "on" | "off" | "broken" | "strict" | "loses answers" = "on";
globalThis.fetch = async (_, options) => {
  if (server === "off") {
    throw new TypeError("no network");
  }
  const body = JSON.parse(String(options?.body));
  if (server === "broken" || server === "strict") {
    return Response.json({ error: { code: server === "strict" ? "invalid" : "failed", message: "No." } }, { status: server === "strict" ? 400 : 500 });
  }
  received.push(body);
  if (server === "loses answers") {
    throw new TypeError("cut off");
  }
  return Response.json({});
};

const { addAnywhere, discard, sendWaiting, waiting } = await import("#core/state/outbox.ts");

beforeEach(() => {
  server = "on";
  received.length = 0;
  waiting().forEach(({ id }) => discard(id));
});

test("with a connection nothing stays behind", async () => {
  assert.equal(await addAnywhere("/api/notes", { name: "a" }), "saved");
  assert.equal(waiting().length, 0);
  assert.match(received[0]?.id ?? "", /^[A-Z2-7]{26}$/);
});

test("without one they wait and are sent in order", async () => {
  server = "off";
  for (const name of ["a", "b"]) {
    assert.equal(await addAnywhere("/api/notes", { name }), "waiting");
    await new Promise((done) => setTimeout(done, 2));
  }
  await sendWaiting();
  assert.equal(waiting().length, 2);
  server = "on";
  await sendWaiting();
  assert.deepEqual(received.map(({ name }) => name), ["a", "b"]);
  assert.equal(waiting().length, 0);
});

test("a lost answer is sent again with the same id", async () => {
  server = "loses answers";
  assert.equal(await addAnywhere("/api/notes", { name: "a" }), "waiting");
  server = "on";
  await sendWaiting();
  assert.equal(received.length, 2);
  assert.equal(received[0]?.id, received[1]?.id);
});

test("what the server refuses is never thrown away", async () => {
  server = "strict";
  await assert.rejects(addAnywhere("/api/notes", { name: "a" }), /No\./); // The form still has it.
  assert.equal(waiting().length, 0);
  server = "off";
  await addAnywhere("/api/notes", { name: "b" });
  server = "broken"; // A problem of the server: later is fine.
  await sendWaiting();
  assert.equal(waiting()[0]?.problem, undefined);
  server = "strict";
  await sendWaiting();
  assert.equal(waiting()[0]?.problem, "No.");
});
