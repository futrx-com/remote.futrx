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
// Command batches in flight at once. Each carries a sequence number and the
// service applies them in that order, so sending them in parallel keeps input
// (a scroll, say) from advancing only once per round trip.
const MAX_SENDS = 3;
const SEND_ATTEMPTS = 3;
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
    this.sendSeq = 0;
    this.sending = 0;
    for (let i = 0; i < POLLERS; i++) void this.poll();
  }

  /** Queues one DevTools command. Batches are numbered and applied in order. */
  send(message) {
    if (this.closed) return;
    this.queue.push(message);
    void this.flush();
  }

  flush() {
    while (!this.closed && this.queue.length && this.sending < MAX_SENDS) {
      const messages = this.queue.splice(0, MAX_BATCH);
      const seq = ++this.sendSeq;
      this.sending++;
      void this.post(seq, messages).finally(() => {
        this.sending--;
        this.flush();
      });
    }
  }

  /** Posts one numbered batch, retrying so a lost one cannot stall the rest. */
  async post(seq, messages) {
    for (let attempt = 1; attempt <= SEND_ATTEMPTS; attempt++) {
      try {
        await this.backend.call(`session/${this.session}/send`, {
          method: "POST",
          body: { seq, messages },
          signal: this.abort.signal,
          ...this.target,
        });
        return;
      } catch (error) {
        if (this.closed) return;
        if (/ended/i.test(String(error?.message))) return this.end();
        if (attempt < SEND_ATTEMPTS) await sleep(150 * attempt);
      }
    }
    this.end();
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
