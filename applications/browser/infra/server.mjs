// Browser service. Runs inside the project container and drives the shared
// Chromium. It serves no page: Remote's host backend (applications/browser/
// backend) relays the drawer's calls here over the LXD bridge, and the drawer's
// UI is part of the Remote page (applications/browser/ui).
//
// Live view uses a session per viewer. The drawer posts DevTools commands to
// /api/session/<id>/send and long-polls /api/session/<id>/recv for events and
// the newest screencast frame, because backend routes carry no WebSocket.
import { execFile } from 'node:child_process';
import { timingSafeEqual } from 'node:crypto';
import { createServer } from 'node:http';
import { connect } from 'node:net';
import { promisify } from 'node:util';

const run = promisify(execFile);
const cdpPort = Number(process.env.BROWSER_CDP_PORT) || 9222;
const chrome = `http://127.0.0.1:${cdpPort}`;
const port = Number(process.env.BROWSER_PORT) || 8856;
const launcher = process.env.BROWSER_LAUNCHER || '/opt/remote-browser/browser-up.sh';
const idleLimitMs = Number(process.env.BROWSER_IDLE_MS) || 20 * 60_000;
// The host backend authenticates with this token. It is set at install time;
// without one only callers inside the container are accepted.
const token = Buffer.from(process.env.BROWSER_ACCESS_TOKEN_B64 ?? '', 'base64');
let starting;
let lastActivity = Date.now();

function startBrowser() {
  starting ??= run(launcher, ['start'], {
    timeout: 60_000,
  }).finally(() => { starting = undefined; });
  return starting;
}

function command(id, method, params = {}) {
  return new Promise((resolve, reject) => {
    const socket = new WebSocket(`ws://127.0.0.1:${cdpPort}/devtools/page/${id}`);
    const timeout = setTimeout(() => finish(new Error('Chromium command timed out.')), 8000);
    function finish(error, result) {
      clearTimeout(timeout);
      socket.close();
      if (error) reject(error);
      else resolve(result);
    }
    socket.onopen = () => socket.send(JSON.stringify({ id: 1, method, params }));
    socket.onmessage = ({ data }) => {
      const message = JSON.parse(data);
      if (message.id !== 1) return;
      finish(message.error && new Error(message.error.message), message.result);
    };
    socket.onerror = socket.onclose = () => finish(new Error('Chromium tab disconnected.'));
  });
}

async function browserRequest(path, method = 'GET') {
  const response = await fetch(chrome + path, { method, signal: AbortSignal.timeout(3500) });
  if (!response.ok) throw new Error('Chromium rejected the request.');
  return response;
}

async function tabs() {
  const pages = await (await browserRequest('/json/list')).json();
  return pages.filter(page => page.type === 'page')
    .map(({ id, title, url, faviconUrl }) => ({ id, title, url, favicon: /^https?:/.test(faviconUrl ?? '') ? faviconUrl : '' }));
}

// Whether something on this port answers HTTP. SSH and other protocols
// either stay silent or reply with their own banner.
function speaksHttp(port) {
  return new Promise(resolve => {
    const socket = connect({ port, host: '127.0.0.1' });
    let seen = '';
    const done = result => { socket.destroy(); resolve(result); };
    socket.setTimeout(1000, () => done(false));
    socket.on('error', () => done(false));
    socket.on('connect', () => socket.write('HEAD / HTTP/1.0\r\nHost: localhost\r\n\r\n'));
    socket.on('data', chunk => {
      seen += chunk.toString('latin1');
      if (seen.length >= 5) done(seen.startsWith('HTTP/'));
    });
    socket.on('close', () => done(false));
  });
}

async function ports() {
  const { stdout } = await run('ss', ['-ltnpH']);
  const found = new Map();
  for (const line of stdout.split('\n')) {
    const [, , , local, , users = ''] = line.trim().split(/\s+/);
    const port = Number(local?.slice(local.lastIndexOf(':') + 1));
    // Chromium's own debugging port is not an application.
    if (!port || port === cdpPort || found.has(port)) continue;
    found.set(port, /\("([^"]+)"/.exec(users)?.[1] ?? 'unknown');
  }
  const checked = await Promise.all([...found].map(async ([port, name]) => (await speaksHttp(port)) && { port, name }));
  return checked.filter(Boolean).sort((a, b) => a.port - b.port);
}

function send(response, status, data) {
  response.writeHead(status, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' });
  response.end(JSON.stringify(data));
}

async function action(body) {
  const { action, id, value } = body;
  if (action === 'start') {
    try { await startBrowser(); }
    catch { throw new Error('Chromium could not start. See /workspace/.browser/browser.log in the project.'); }
    return {};
  }
  if (action === 'new') {
    const page = await (await browserRequest('/json/new?about:blank', 'PUT')).json();
    return { id: page.id };
  }
  if (!/^[a-f0-9]{32}$/i.test(id ?? '') || !(await tabs()).some(page => page.id === id)) {
    throw new Error('This tab is no longer available.');
  }
  switch (action) {
    case 'activate':
      await browserRequest('/json/activate/' + id);
      return {};
    case 'close':
      // Chromium exits when its last tab closes, which would also end the
      // agents' session, so a blank tab takes the closed tab's place.
      if ((await tabs()).length === 1) await browserRequest('/json/new?about:blank', 'PUT');
      await browserRequest('/json/close/' + id);
      return {};
    case 'navigate': {
      const url = new URL(value);
      if (!['http:', 'https:'].includes(url.protocol)) throw new Error('Enter an HTTP or HTTPS address.');
      const result = await command(id, 'Page.navigate', { url: url.href });
      if (result.errorText) throw new Error(result.errorText);
      return {};
    }
    case 'reload':
      return command(id, 'Page.reload');
    case 'screenshot':
      return command(id, 'Page.captureScreenshot', { format: 'png' });
    case 'find':
      return command(id, 'Runtime.evaluate', {
        expression: `window.find(${JSON.stringify(String(value).slice(0, 300))}, false, false, true)`,
        returnByValue: true,
      });
    case 'history':
      return command(id, 'Page.getNavigationHistory');
    case 'back':
    case 'forward': {
      const { currentIndex, entries } = await command(id, 'Page.getNavigationHistory');
      const entry = entries[currentIndex + (action === 'back' ? -1 : 1)];
      if (entry) await command(id, 'Page.navigateToHistoryEntry', { entryId: entry.id });
      return {};
    }
    default:
      throw new Error('Unknown browser action.');
  }
}

// ---- Live sessions ---------------------------------------------------------

// Server-issued DevTools command ids; replies to them are not forwarded.
const serverIds = 1e9;
const maxSessions = 8;
const maxEvents = 1000;
const maxPollMs = 25_000;
const sessionIdleMs = 20_000;
// A poll that has only command replies to return waits this long for a frame
// to travel with them; a poll spent on replies alone leaves the next frame with
// nobody waiting for it.
const coalesceMs = 30;
const maxSendBytes = 256 * 1024;
const sessions = new Map();

class Session {
  constructor(id, tab) {
    this.id = id;
    this.events = [];
    this.eventSeq = 0;
    this.frame = undefined;
    this.frameSeq = 0;
    this.deliveredFrame = 0;
    this.waiters = new Set();
    this.nextId = serverIds;
    // Command batches are numbered by the viewer and may arrive out of order.
    this.nextSend = 1;
    this.heldSends = new Map();
    this.closed = false;
    this.lastPoll = Date.now();
    // Node's client sends no Origin header, so the page socket needs no
    // --remote-allow-origins change.
    this.chromium = new WebSocket(`ws://127.0.0.1:${cdpPort}/devtools/page/${tab}`);
    this.ready = new Promise((resolve, reject) => {
      const timeout = setTimeout(() => { reject(new Error('Chromium tab did not respond.')); this.close(); }, 5000);
      this.chromium.onopen = () => { clearTimeout(timeout); resolve(); };
      this.chromium.onerror = () => { clearTimeout(timeout); reject(new Error('Chromium tab disconnected.')); };
    });
    this.ready.catch(() => {});
    this.chromium.onclose = () => this.close();
    this.chromium.onmessage = ({ data }) => this.fromChromium(String(data));
  }

  fromChromium(data) {
    if (data.slice(0, 64).includes('"Page.screencastFrame"')) {
      const params = JSON.parse(data).params;
      // A frame nobody collected is stale. Acknowledging it lets Chromium
      // paint the next one; the newest frame is acknowledged when delivered.
      if (this.frame) this.acknowledge(this.frame.sessionId);
      this.frame = { seq: ++this.frameSeq, sessionId: params.sessionId, bytes: Buffer.from(params.data, 'base64') };
      return this.wake();
    }
    if (data.startsWith('{"id":') && Number(/^\{"id":(\d+)/.exec(data)?.[1]) >= serverIds) return;
    this.events.push({ seq: ++this.eventSeq, message: data });
    if (this.events.length > maxEvents) this.events.splice(0, this.events.length - maxEvents);
    this.wake();
  }

  acknowledge(sessionId) {
    if (this.chromium.readyState !== WebSocket.OPEN) return;
    this.chromium.send(JSON.stringify({ id: this.nextId++, method: 'Page.screencastFrameAck', params: { sessionId } }));
  }

  // Validates a batch, then applies it once every earlier batch has been.
  async send(seq, messages) {
    await this.ready;
    // A batch without a number comes from a viewer older than numbering.
    if (seq !== undefined && (!Number.isInteger(seq) || seq < 1)) throw new Error('Invalid DevTools command.');
    for (const message of messages) {
      if (!Number.isInteger(message?.id) || message.id <= 0 || message.id >= serverIds ||
          typeof message.method !== 'string' || (message.params && typeof message.params !== 'object')) {
        throw new Error('Invalid DevTools command.');
      }
    }
    if (seq === undefined) return this.dispatch(messages);
    if (seq < this.nextSend) return;
    if (this.heldSends.size >= 50) throw new Error('Too many pending commands.');
    this.heldSends.set(seq, { messages, at: Date.now() });
    this.drainSends();
  }

  drainSends() {
    for (;;) {
      let batch = this.heldSends.get(this.nextSend);
      if (!batch) {
        // A batch that never arrives must not stall the ones behind it.
        const [seq, oldest] = [...this.heldSends].sort(([a], [b]) => a - b)[0] ?? [];
        if (!oldest || Date.now() - oldest.at < 3000) return;
        this.nextSend = seq;
        batch = oldest;
      }
      this.heldSends.delete(this.nextSend++);
      this.dispatch(batch.messages);
    }
  }

  dispatch(messages) {
    for (const message of messages) {
      this.chromium.send(JSON.stringify({ id: message.id, method: message.method, params: message.params ?? {} }));
    }
  }

  pending(after) {
    return this.closed || this.events.some(event => event.seq > after) ||
      (this.frame && this.frame.seq > this.deliveredFrame);
  }

  wake() {
    for (const wake of [...this.waiters]) wake();
  }

  // Resolves with whatever is newer than `after`, waiting up to waitMs for
  // something to arrive. Several polls may be outstanding so a round trip
  // never leaves the view without a frame on the way.
  async poll(after, waitMs) {
    this.lastPoll = Date.now();
    const deadline = Date.now() + Math.min(waitMs, maxPollMs);
    // Every outstanding poll is woken by a new frame, but only one can have
    // it; the others go back to waiting so each frame goes to a different
    // poll and the round trips overlap.
    while (!this.pending(after) && Date.now() < deadline) {
      await new Promise(resolve => {
        const finish = () => { clearTimeout(timer); this.waiters.delete(finish); resolve(); };
        const timer = setTimeout(finish, deadline - Date.now());
        this.waiters.add(finish);
      });
    }
    const hasFrame = () => this.frame && this.frame.seq > this.deliveredFrame;
    const coalesceUntil = Date.now() + coalesceMs;
    while (!this.closed && !hasFrame() && Date.now() < coalesceUntil) {
      await new Promise(resolve => {
        const finish = () => { clearTimeout(timer); this.waiters.delete(finish); resolve(); };
        const timer = setTimeout(finish, coalesceUntil - Date.now());
        this.waiters.add(finish);
      });
    }
    this.lastPoll = Date.now();
    const events = this.events.filter(event => event.seq > after).slice(0, 200);
    const frame = this.frame && this.frame.seq > this.deliveredFrame ? this.frame : undefined;
    if (frame) {
      this.deliveredFrame = frame.seq;
      this.frame = undefined;
      this.acknowledge(frame.sessionId);
    }
    return { closed: this.closed, events, frame };
  }

  close() {
    if (this.closed) return;
    this.closed = true;
    sessions.delete(this.id);
    try { this.chromium.close(); } catch { /* Already closed. */ }
    this.wake();
  }
}

// head: JSON { closed, events, frame: { seq } | null }, then the JPEG bytes.
function encodeEnvelope({ closed, events, frame }) {
  const head = Buffer.from(JSON.stringify({ closed, events, frame: frame ? { seq: frame.seq } : null }));
  const length = Buffer.alloc(4);
  length.writeUInt32BE(head.length);
  return Buffer.concat([length, head, frame?.bytes ?? Buffer.alloc(0)]);
}

setInterval(() => {
  for (const session of sessions.values()) {
    if (Date.now() - session.lastPoll > sessionIdleMs) session.close();
    else session.drainSends();
  }
}, 5000).unref();

async function openSession(tab) {
  if (!/^[a-f0-9]{32}$/i.test(tab ?? '') || !(await tabs()).some(page => page.id === tab)) {
    throw new Error('This tab is no longer available.');
  }
  if (sessions.size >= maxSessions) throw new Error('Too many open views.');
  const id = crypto.randomUUID();
  const session = new Session(id, tab);
  sessions.set(id, session);
  await session.ready;
  return session;
}

// ---- HTTP ------------------------------------------------------------------

function authorized(request) {
  const address = request.socket.remoteAddress ?? '';
  if (address === '127.0.0.1' || address === '::1' || address === '::ffff:127.0.0.1') return true;
  const given = Buffer.from(String(request.headers['x-browser-token'] ?? ''));
  return token.length > 0 && given.length === token.length && timingSafeEqual(given, token);
}

async function readJson(request, limit = 16_384) {
  let body = '';
  for await (const chunk of request) {
    body += chunk;
    if (body.length > limit) throw Object.assign(new Error('Request too large.'), { status: 413 });
  }
  return JSON.parse(body || '{}');
}

const server = createServer(async (request, response) => {
  lastActivity = Date.now();
  response.setHeader('X-Content-Type-Options', 'nosniff');
  try {
    if (!authorized(request)) return send(response, 401, { error: 'Not authorized.' });
    const url = new URL(request.url ?? '/', 'http://service');
    const path = url.pathname;
    if (request.method === 'GET' && path === '/api/ports') return send(response, 200, await ports());
    if (request.method === 'GET' && path === '/api/tabs') return send(response, 200, await tabs());
    if (request.method === 'POST' && path === '/api/action') {
      return send(response, 200, await action(await readJson(request)));
    }
    if (request.method === 'POST' && path === '/api/session') {
      const session = await openSession((await readJson(request)).tab);
      return send(response, 200, { session: session.id });
    }
    const match = /^\/api\/session\/([0-9a-f-]{36})(?:\/(send|recv))?$/.exec(path);
    if (match) {
      const session = sessions.get(match[1]);
      if (!session) return send(response, 404, { error: 'This view has ended.' });
      if (request.method === 'DELETE' && !match[2]) {
        session.close();
        return send(response, 200, {});
      }
      if (request.method === 'POST' && match[2] === 'send') {
        const { seq, messages } = await readJson(request, maxSendBytes);
        if (!Array.isArray(messages) || messages.length > 200) throw new Error('Invalid DevTools command.');
        await session.send(seq, messages);
        return send(response, 200, {});
      }
      if (request.method === 'GET' && match[2] === 'recv') {
        const after = Number(url.searchParams.get('after')) || 0;
        const wait = Number(url.searchParams.get('wait')) || 0;
        const result = await session.poll(after, wait);
        response.writeHead(200, { 'Content-Type': 'application/octet-stream', 'Cache-Control': 'no-store' });
        return response.end(encodeEnvelope(result));
      }
    }
    send(response, 404, { error: 'Route not found.' });
  } catch (error) {
    const message = error.message === 'fetch failed' ? 'Chromium is offline. Choose Try again to start it.' : error.message;
    send(response, error.status ?? 503, { error: message });
  }
});

server.listen(port, process.env.BROWSER_BIND || '0.0.0.0');

// Stop Chromium after it has been idle: no request to this service, and no
// client (live view or agent) holding a DevTools connection.
async function stopWhenIdle() {
  try {
    const { stdout } = await run('ss', ['-H', '-tn', 'state', 'established', `( sport = :${cdpPort} )`]);
    if (stdout.trim()) lastActivity = Date.now();
    else if (Date.now() - lastActivity > idleLimitMs) {
      await run(launcher, ['stop']);
      lastActivity = Date.now();
    }
  } catch {}
}
setInterval(stopWhenIdle, 60_000).unref();
