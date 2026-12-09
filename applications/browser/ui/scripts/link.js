// The viewer's connection to the browser service: one WebSocket, relayed by
// Remote, carrying DevTools commands and events for the viewed tab, screencast
// frames, pushed tab-list updates and the toolbar's small requests. Nothing
// polls. If the socket drops (a mobile network, a Remote restart) it
// reconnects with a fresh ticket and tells the view, which re-attaches.

const RECONNECT_BASE_MS = 1000;
const RECONNECT_MAX_MS = 60_000;
const RPC_TIMEOUT_MS = 75_000;

export class Link {
  /**
   * @param {object} options
   * @param {() => Promise<string>} options.ticket Mints a one-use ticket.
   * @param {string} options.url The socket URL, without the ticket.
   * @param {typeof WebSocket} [options.WebSocketImpl]
   * @param {object} handlers onOpen, onState, onTabs, onAttached, onDetached,
   *   onCdp, onFrame, onLink, onAgentCursor
   */
  constructor({ ticket, url, WebSocketImpl = WebSocket }, handlers) {
    this.mintTicket = ticket;
    this.url = url;
    this.WebSocketImpl = WebSocketImpl;
    this.handlers = handlers;
    this.socket = undefined;
    this.closed = false;
    this.failures = 0;
    this.rid = 0;
    this.pending = new Map();
    this.timer = undefined;
    void this.connect();
  }

  get open() {
    return this.socket?.readyState === 1;
  }

  async connect() {
    if (this.closed) return;
    this.handlers.onState?.(this.failures ? "reconnecting" : "connecting");
    let socket;
    try {
      const ticket = await this.mintTicket();
      if (this.closed) return;
      socket = new this.WebSocketImpl(`${this.url}?ticket=${encodeURIComponent(ticket)}`);
    } catch (error) {
      this.handlers.onState?.("error", error);
      return this.retry();
    }
    socket.binaryType = "arraybuffer";
    this.socket = socket;
    this.frameViewport = undefined;
    socket.onmessage = (event) => {
      if (this.socket === socket) this.receive(event.data, socket);
    };
    socket.onerror = () => socket.close();
    socket.onclose = () => {
      if (this.socket !== socket) return;
      this.socket = undefined;
      this.failPending(new Error("Connection lost."));
      if (!this.closed) {
        this.handlers.onState?.("reconnecting");
        this.retry();
      }
    };
  }

  retry() {
    if (this.closed) return;
    this.failures++;
    const delay = Math.min(RECONNECT_BASE_MS * 2 ** (this.failures - 1), RECONNECT_MAX_MS);
    this.timer = setTimeout(() => void this.connect(), delay);
  }

  failPending(error) {
    for (const { reject, timer } of this.pending.values()) {
      clearTimeout(timer);
      reject(error);
    }
    this.pending.clear();
  }

  receive(data, socket) {
    if (typeof data !== "string") {
      // A screencast frame. Acknowledge it so the service sends the next.
      socket.send(new ArrayBuffer(0));
      this.handlers.onFrame?.(new Uint8Array(data), this.frameViewport);
      return;
    }
    const message = JSON.parse(data);
    switch (message.t) {
      case "hello":
        this.failures = 0;
        this.handlers.onState?.("open");
        this.handlers.onOpen?.();
        break;
      case "cdp":
        this.handlers.onCdp?.(message.m);
        break;
      case "tabs":
        this.handlers.onTabs?.(message.tabs, Boolean(message.down));
        break;
      case "attached":
        this.handlers.onAttached?.(message.tab, message.error);
        break;
      case "detached":
        this.handlers.onDetached?.(message.tab);
        break;
      case "agent-cursor":
        this.handlers.onAgentCursor?.(message);
        break;
      case "frame-viewport":
        this.frameViewport = message;
        break;
      case "link":
        this.handlers.onLink?.(message.ackMs);
        break;
      case "rpc": {
        const waiter = this.pending.get(message.rid);
        if (!waiter) break;
        this.pending.delete(message.rid);
        clearTimeout(waiter.timer);
        if (message.ok) waiter.resolve(message.result);
        else waiter.reject(new Error(message.error || "Browser request failed."));
        break;
      }
      default:
        break;
    }
  }

  send(value) {
    if (!this.open) return false;
    this.socket.send(JSON.stringify(value));
    return true;
  }

  /** A request/response call to the service: tabs, ports, action. */
  rpc(name, args) {
    if (!this.open) return Promise.reject(new Error("Not connected."));
    const rid = ++this.rid;
    const reply = new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(rid);
        reject(new Error("The browser did not answer."));
      }, RPC_TIMEOUT_MS);
      this.pending.set(rid, { resolve, reject, timer });
    });
    this.send({ op: "rpc", rid, name, args });
    return reply;
  }

  attach(tab) {
    return this.send({ op: "attach", tab });
  }

  detach() {
    return this.send({ op: "detach" });
  }

  /** One DevTools command for the attached tab. */
  cdp(message) {
    return this.send({ op: "cdp", m: message });
  }

  close() {
    if (this.closed) return;
    this.closed = true;
    clearTimeout(this.timer);
    this.failPending(new Error("Closed."));
    const socket = this.socket;
    this.socket = undefined;
    try { socket?.close(); } catch { /* Already closed. */ }
  }
}

/** The WebSocket URL for this install, derived from its backend route. */
export function socketUrl(backendUrl, origin) {
  const url = new URL(backendUrl, origin);
  url.pathname = url.pathname.replace(/\/backend\/[^/]*$/, "/socket/ws");
  url.search = "";
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  return url.toString();
}
