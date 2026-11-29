// A live DevTools session over Remote's backend routes. Routes carry no
// WebSocket, so commands go out as batched POSTs and results come back on
// long polls: events in order, and only the newest screencast frame.
//
// Several polls are kept outstanding so one round trip never leaves the view
// waiting for a frame. Responses can then arrive out of order; events carry a
// sequence number and are delivered strictly in order, and a frame older than
// the last one drawn is dropped.

const POLLERS = 3;
const POLL_WAIT_MS = 20_000;
const MAX_BATCH = 200;
const MAX_FAILURES = 5;

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/** Splits one poll response: [u32 length][JSON head][JPEG bytes]. */
export function decodeEnvelope(buffer) {
  const length = new DataView(buffer).getUint32(0);
  const head = JSON.parse(new TextDecoder().decode(new Uint8Array(buffer, 4, length)));
  const frame = head.frame ? new Uint8Array(buffer, 4 + length) : null;
  return { closed: Boolean(head.closed), events: head.events ?? [], frame, frameSeq: head.frame?.seq ?? 0 };
}

export class Pipe {
  constructor(backend, target, session, { onEvent, onFrame, onClose }) {
    this.backend = backend;
    this.target = target;
    this.session = session;
    this.onEvent = onEvent;
    this.onFrame = onFrame;
    this.onClose = onClose;
    this.closed = false;
    this.abort = new AbortController();
    this.delivered = 0;
    this.held = new Map();
    this.frameSeq = 0;
    this.nonce = 0;
    this.queue = [];
    this.sending = false;
    for (let i = 0; i < POLLERS; i++) void this.poll();
  }

  /** Queues one DevTools command. Commands are sent in order, in batches. */
  send(message) {
    if (this.closed) return;
    this.queue.push(message);
    void this.flush();
  }

  async flush() {
    if (this.sending || !this.queue.length || this.closed) return;
    this.sending = true;
    const messages = this.queue.splice(0, MAX_BATCH);
    try {
      await this.backend.call(`session/${this.session}/send`, {
        method: "POST",
        body: { messages },
        signal: this.abort.signal,
        ...this.target,
      });
    } catch (error) {
      if (!this.closed && /ended/i.test(String(error?.message))) this.end();
    } finally {
      this.sending = false;
      if (this.queue.length) void this.flush();
    }
  }

  async poll() {
    let failures = 0;
    while (!this.closed) {
      try {
        const response = await this.backend.fetch(`session/${this.session}/recv`, {
          // Every poll needs its own URL: the browser's HTTP cache lets only one
          // request for a given URL run at a time, which would undo the overlap.
          query: { after: this.delivered, wait: POLL_WAIT_MS, r: ++this.nonce },
          signal: this.abort.signal,
          ...this.target,
        });
        if (response.status === 404) return this.end();
        if (!response.ok) throw new Error(`poll failed: ${response.status}`);
        failures = 0;
        if (this.accept(decodeEnvelope(await response.arrayBuffer()))) return;
      } catch (error) {
        if (this.closed || error?.name === "AbortError") return;
        if (++failures > MAX_FAILURES) return this.end();
        await sleep(Math.min(250 * failures, 2000));
      }
    }
  }

  /** Delivers what a poll returned; true when the session has ended. */
  accept({ closed, events, frame, frameSeq }) {
    for (const event of events) {
      if (event.seq <= this.delivered) continue;
      this.held.set(event.seq, event.message);
    }
    while (this.held.has(this.delivered + 1)) {
      const raw = this.held.get(++this.delivered);
      this.held.delete(this.delivered);
      this.onEvent(JSON.parse(raw));
    }
    if (frame && frameSeq > this.frameSeq) {
      this.frameSeq = frameSeq;
      this.onFrame(frame);
    }
    if (closed) this.end();
    return closed;
  }

  /** The service ended the session. */
  end() {
    if (this.closed) return;
    this.closed = true;
    this.abort.abort();
    this.onClose();
  }

  /** The owner is done; tell the service so it stops streaming. */
  close() {
    if (this.closed) return;
    this.closed = true;
    this.abort.abort();
    this.backend
      .fetch(`session/${this.session}`, { method: "DELETE", ...this.target })
      .catch(() => {});
  }
}

/** Opens a session on one tab. */
export function createPipeFactory(backend, target) {
  return async function openPipe(tab, handlers) {
    const { session } = await backend.call("session", { method: "POST", body: { tab }, ...target });
    return new Pipe(backend, target, session, handlers);
  };
}
