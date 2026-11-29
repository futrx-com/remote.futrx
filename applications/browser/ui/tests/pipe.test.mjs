import assert from "node:assert/strict";
import test from "node:test";
import { Pipe, decodeEnvelope } from "../scripts/pipe.js";

const envelope = ({ closed = false, events = [], frame } = {}) => {
  const head = new TextEncoder().encode(JSON.stringify({ closed, events, frame: frame ? { seq: frame.seq } : null }));
  const body = new Uint8Array(4 + head.length + (frame?.bytes.length ?? 0));
  new DataView(body.buffer).setUint32(0, head.length);
  body.set(head, 4);
  if (frame) body.set(frame.bytes, 4 + head.length);
  return body.buffer;
};
const event = (seq, message) => ({ seq, message: JSON.stringify(message) });

/** A backend whose polls resolve from a script, so ordering can be controlled. */
function fakeBackend() {
  const state = { sent: [], polls: [], deleted: 0 };
  return {
    state,
    call: async (path, options) => { state.sent.push({ path, body: options.body }); return {}; },
    fetch: (path, options) => {
      if (options.method === "DELETE") { state.deleted++; return Promise.resolve({ ok: true }); }
      return new Promise((resolve, reject) => {
        state.polls.push({ path, query: options.query, resolve, reject });
        options.signal?.addEventListener("abort", () => reject(Object.assign(new Error("aborted"), { name: "AbortError" })));
      });
    },
  };
}
const respond = (poll, buffer, status = 200) =>
  poll.resolve({ ok: status < 400, status, arrayBuffer: async () => buffer });
const tick = () => new Promise((resolve) => setTimeout(resolve, 0));

function open(backend) {
  const seen = { events: [], frames: [], closed: 0 };
  const pipe = new Pipe(backend, { projectId: "p" }, "s1", {
    onEvent: (e) => seen.events.push(e),
    onFrame: (f) => seen.frames.push(f),
    onClose: () => seen.closed++,
  });
  return { pipe, seen };
}

test("decodes a poll response into events and a frame", () => {
  const bytes = new Uint8Array([0xff, 0xd8, 0xff, 0xd9]);
  const decoded = decodeEnvelope(envelope({ events: [event(1, { id: 1 })], frame: { seq: 7, bytes } }));
  assert.equal(decoded.events.length, 1);
  assert.equal(decoded.frameSeq, 7);
  assert.deepEqual([...decoded.frame], [...bytes]);
  assert.equal(decodeEnvelope(envelope()).frame, null);
});

test("keeps three polls outstanding and asks only for newer events", async () => {
  const backend = fakeBackend();
  open(backend);
  assert.equal(backend.state.polls.length, 3);
  assert.deepEqual(backend.state.polls.map((p) => p.query.after), [0, 0, 0]);
  // Distinct URLs, so the browser cache cannot serialize the overlapping polls.
  assert.equal(new Set(backend.state.polls.map((p) => p.query.r)).size, 3);
});

test("delivers events in order even when responses arrive out of order", async () => {
  const backend = fakeBackend();
  const { seen } = open(backend);
  const [first, second] = backend.state.polls;
  // The later response (events 3-4) arrives before the earlier one (1-2).
  respond(second, envelope({ events: [event(3, { n: 3 }), event(4, { n: 4 })] }));
  await tick();
  assert.deepEqual(seen.events, []);
  respond(first, envelope({ events: [event(1, { n: 1 }), event(2, { n: 2 })] }));
  await tick();
  assert.deepEqual(seen.events.map((e) => e.n), [1, 2, 3, 4]);
});

test("drops duplicate events and stale frames", async () => {
  const backend = fakeBackend();
  const { seen } = open(backend);
  const [a, b, c] = backend.state.polls;
  respond(a, envelope({ events: [event(1, { n: 1 })], frame: { seq: 5, bytes: new Uint8Array([1]) } }));
  await tick();
  respond(b, envelope({ events: [event(1, { n: 1 })], frame: { seq: 4, bytes: new Uint8Array([2]) } }));
  await tick();
  respond(c, envelope({ frame: { seq: 6, bytes: new Uint8Array([3]) } }));
  await tick();
  assert.equal(seen.events.length, 1);
  assert.deepEqual(seen.frames.map((f) => f[0]), [1, 3]);
  // A finished poll is replaced right away and resumes after what was delivered.
  assert.ok(backend.state.polls.slice(3).every((p) => p.query.after === 1));
});

test("a closed envelope or an unknown session ends the pipe once", async () => {
  const backend = fakeBackend();
  const { seen } = open(backend);
  respond(backend.state.polls[0], envelope({ closed: true }));
  await tick();
  respond(backend.state.polls[1], new ArrayBuffer(0), 404);
  await tick();
  assert.equal(seen.closed, 1);
});

test("sends up to three numbered batches at once and queues the rest", async () => {
  const backend = fakeBackend();
  let release;
  const gate = new Promise((resolve) => { release = resolve; });
  const original = backend.call;
  backend.call = async (path, options) => { const result = await original(path, options); await gate; return result; };
  const { pipe } = open(backend);
  for (const method of ["A", "B", "C", "D", "E"]) {
    pipe.send({ id: 1, method });
    await tick();
  }
  // Three batches are out, numbered 1-3; D and E wait for a free slot.
  assert.deepEqual(backend.state.sent.map((s) => s.body.seq), [1, 2, 3]);
  release();
  await tick(); await tick();
  assert.deepEqual(backend.state.sent.map((s) => s.body.seq), [1, 2, 3, 4]);
  assert.deepEqual(backend.state.sent[3].body.messages.map((m) => m.method), ["D", "E"]);
});

test("a failed batch is retried with the same number, then the pipe ends", async () => {
  const backend = fakeBackend();
  let calls = 0;
  backend.call = async (path, options) => {
    calls++;
    backend.state.sent.push({ path, body: options.body });
    throw new Error("network down");
  };
  const { pipe, seen } = open(backend);
  pipe.send({ id: 1, method: "A" });
  await new Promise((resolve) => setTimeout(resolve, 1000));
  assert.equal(calls, 3);
  assert.deepEqual(backend.state.sent.map((s) => s.body.seq), [1, 1, 1]);
  assert.equal(seen.closed, 1);
});

test("closing stops the polls and ends the service's session without calling onClose", async () => {
  const backend = fakeBackend();
  const { pipe, seen } = open(backend);
  pipe.close();
  await tick();
  assert.equal(backend.state.deleted, 1);
  assert.equal(seen.closed, 0);
  pipe.send({ id: 9, method: "late" });
  assert.equal(backend.state.sent.length, 0);
});
