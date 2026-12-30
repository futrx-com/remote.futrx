import assert from "node:assert/strict";
import { afterEach, beforeEach, mock, test } from "node:test";

type Listener = () => void;
const listeners = new Map<string, Set<Listener>>();
const events = {
  addEventListener: (name: string, listener: Listener) => listeners.set(name, (listeners.get(name) ?? new Set()).add(listener)),
  removeEventListener: (name: string, listener: Listener) => listeners.get(name)?.delete(listener)
};
const page = { ...events, visibilityState: "visible" };
Object.assign(globalThis, { document: page, window: events, location: { href: "https://app.example/list" } });
const say = (name: string) => [...(listeners.get(name) ?? [])].forEach((listener) => listener());

// The server's side of each request.
interface Call {
  write: (text: string) => void;
  end: () => void;
  signal: AbortSignal;
}
let calls: Call[] = [];
let answer: (() => Response) | null = null;
globalThis.fetch = async (_, options) => {
  if (answer) {
    calls.push({ write() {}, end() {}, signal: options?.signal as AbortSignal });
    return answer();
  }
  const signal = options?.signal as AbortSignal;
  const body = new ReadableStream<Uint8Array>({
    start(control) {
      calls.push({ signal, write: (text) => control.enqueue(new TextEncoder().encode(text)), end: () => control.close() });
      signal.addEventListener("abort", () => control.error(signal.reason));
    }
  });
  return new Response(body);
};

class FakeSocket {
  static OPEN = 1;
  static all: FakeSocket[] = [];
  readyState = 0;
  sent: unknown[] = [];
  address: string;
  onopen?: () => void;
  onmessage?: (event: { data: unknown }) => void;
  onclose?: (event: { code: number; reason: string }) => void;
  constructor(address: URL) {
    this.address = address.href;
    FakeSocket.all.push(this);
  }
  open() {
    this.readyState = 1;
    this.onopen?.();
  }
  send(message: unknown) {
    this.sent.push(message);
  }
  close() {
    this.readyState = 3;
  }
}
Object.assign(globalThis, { WebSocket: FakeSocket });

const { openStream } = await import("#core/transport/stream.ts");
const { openSocket } = await import("#core/transport/socket.ts");

const settle = async () => {
  for (let n = 0; n < 20; n += 1) {
    await Promise.resolve();
  }
  await new Promise((done) => setImmediate(done));
};
const later = async (milliseconds: number) => {
  mock.timers.tick(milliseconds);
  await settle();
};

beforeEach(() => {
  mock.timers.enable({ apis: ["setTimeout"] });
  calls = [];
  answer = null;
  FakeSocket.all = [];
  page.visibilityState = "visible";
});
afterEach(() => mock.timers.reset());

function listen() {
  const got: unknown[] = [];
  const states: string[] = [];
  const stop = openStream("/api/x", (message) => got.push(message), ({ state, problem }) => states.push(problem ? `${state}: ${problem.message}` : state));
  return { got, states, stop, state: () => states.at(-1) };
}

test("a stream gives messages, also when they arrive in pieces", async () => {
  const { got, states, stop } = listen();
  await settle();
  calls[0]?.write('event: beat\ndata: {}\n\nevent: message\ndata: {"n":1}\n\nevent: mess');
  calls[0]?.write('age\ndata: {"n":2}\n\n');
  await settle();
  assert.deepEqual(got, [{ n: 1 }, { n: 2 }]);
  assert.deepEqual(states, ["open"]);
  stop();
  assert.ok(calls[0]?.signal.aborted);
  assert.equal(listeners.get("visibilitychange")?.size, 0);
});

test("a stream that was cut off or went silent connects again", async () => {
  const { stop, state } = listen();
  await settle();
  calls[0]?.end();
  await settle();
  assert.match(state() ?? "", /^connecting: /);
  await later(1300);
  assert.equal(calls.length, 2);
  assert.equal(state(), "open");
  await later(61_000);
  assert.ok(calls[1]?.signal.aborted);
  await later(1300);
  assert.equal(calls.length, 3);
  stop();
  await later(60_000);
  assert.equal(calls.length, 3);
});

test("a finished or refused stream stays closed", async () => {
  const finished = listen();
  await settle();
  calls[0]?.write("event: done\ndata: {}\n\n");
  await settle();
  assert.equal(finished.state(), "closed");
  answer = () => Response.json({ error: { code: "not_found", message: "It is gone." } }, { status: 404 });
  const refused = listen();
  await settle();
  assert.equal(refused.state(), "closed: It is gone.");
  await later(60_000);
  assert.equal(calls.length, 2);
});

test("while the server is away it tries less and less often", async () => {
  answer = () => new Response("", { status: 502 });
  const { stop } = listen();
  await settle();
  for (let second = 0; second < 120; second += 1) {
    await later(1000);
  }
  assert.ok(calls.length >= 6 && calls.length <= 12, `${calls.length} tries`);
  stop();
});

test("in the background nothing stays connected", async () => {
  const { stop } = listen();
  await settle();
  page.visibilityState = "hidden";
  say("visibilitychange");
  await later(60_000);
  assert.ok(calls[0]?.signal.aborted);
  assert.equal(calls.length, 1);
  page.visibilityState = "visible";
  say("visibilitychange");
  await settle();
  assert.equal(calls.length, 2);
  stop();
});

test("a socket talks both ways, and says when it can't send", async () => {
  const got: unknown[] = [];
  const states: string[] = [];
  const socket = openSocket("/api/room", (message) => got.push(message), ({ state, problem }) => states.push(problem ? `${state}: ${problem.message}` : state));
  const [first] = FakeSocket.all;
  assert.equal(first?.address, "wss://app.example/api/room");
  assert.equal(socket.send({ text: "early" }), false);
  first?.open();
  assert.equal(socket.send({ text: "hi" }), true);
  first?.onmessage?.({ data: "beat" });
  first?.onmessage?.({ data: '{"text":"hello"}' });
  assert.deepEqual(first?.sent, ['{"text":"hi"}', "beat"]);
  assert.deepEqual(got, [{ text: "hello" }]);
  first?.onclose?.({ code: 1006, reason: "" });
  await settle();
  assert.equal(socket.send({ text: "lost" }), false);
  await later(1300);
  const second = FakeSocket.all[1];
  second?.open();
  second?.onclose?.({ code: 4404, reason: "It is gone." });
  await settle();
  assert.equal(states.at(-1), "closed: It is gone.");
  await later(60_000);
  assert.equal(FakeSocket.all.length, 2);
});
