// Browser service. Runs inside the project container and drives the shared
// Chromium. It serves no page: the drawer's UI is part of the Remote page
// (applications/browser/ui) and talks to this service over one WebSocket that
// Remote relays (the application's `socket` declaration), authenticated by a
// short-lived ticket the application's host backend mints.
//
// One socket per viewer carries everything, so nothing polls: DevTools
// commands and events for the viewed tab, screencast frames (binary), tab list
// updates pushed as Chromium reports them, and the small requests the toolbar
// makes (open a tab, navigate, list local web servers).
import { execFile } from 'node:child_process';
import { createHash, createHmac, randomUUID, timingSafeEqual } from 'node:crypto';
import { createServer } from 'node:http';
import { connect } from 'node:net';
import { promisify } from 'node:util';
import { saveScreenshot } from './screenshot.mjs';
import { readMessages, writeFrame } from './websocket.mjs';
import { createBrowserHttpHandler } from './http_api.mjs';

const run = promisify(execFile);
const cdpPort = Number(process.env.BROWSER_CDP_PORT) || 9222;
const chrome = `http://127.0.0.1:${cdpPort}`;
const port = Number(process.env.BROWSER_PORT) || 8856;
const launcher = process.env.BROWSER_LAUNCHER || '/opt/remote-browser/browser-up.sh';
const idleLimitMs = Number(process.env.BROWSER_IDLE_MS) || 20 * 60_000;
// Shared with the host backend, which mints tickets with it. Without one only
// callers inside the container are accepted.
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
  return devToolsCommand(new WebSocket(`ws://127.0.0.1:${cdpPort}/devtools/page/${id}`), method, params);
}

function devToolsCommand(socket, method, params = {}, keepOpen = false) {
  return new Promise((resolve, reject) => {
    const timeout = setTimeout(() => finish(new Error('Chromium command timed out.')), 8000);
    function finish(error, result) {
      clearTimeout(timeout);
      socket.onclose = socket.onerror = socket.onmessage = null;
      if (!keepOpen || error) socket.close();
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

async function browserSocket() {
  const { webSocketDebuggerUrl } = await (await browserRequest('/json/version')).json();
  return new WebSocket(webSocketDebuggerUrl);
}

// Each user and viewer gets a Chromium context in the same process. Keep it alive
// across transient transport failures, and let Chromium dispose of it when
// the owning DevTools connection closes.
const browserSessions = new Map();

function browserSession(key) {
  let session = browserSessions.get(key);
  if (session) return session;
  session = { viewers: 0 };
  browserSessions.set(key, session);
  session.ready = (async () => {
    const socket = await browserSocket();
    const { browserContextId } = await devToolsCommand(socket, 'Target.createBrowserContext', {
      disposeOnDetach: true,
    }, true);
    session.context = browserContextId;
    session.socket = socket;
    socket.onclose = () => {
      if (browserSessions.get(key) === session) browserSessions.delete(key);
    };
    await newTab(browserContextId);
  })().catch(error => {
    session.socket?.close();
    if (browserSessions.get(key) === session) browserSessions.delete(key);
    throw error;
  });
  return session;
}

function releaseBrowserSession(key, session) {
  if (--session.viewers) return;
  session.timer = setTimeout(() => {
    session.socket?.close();
    if (!session.socket && browserSessions.get(key) === session) browserSessions.delete(key);
  }, 120_000);
}

async function tabs(context) {
  const pages = await (await browserRequest('/json/list')).json();
  const { targetInfos } = await devToolsCommand(await browserSocket(), 'Target.getTargets');
  const scoped = new Set(targetInfos.filter(target => target.browserContextId === context).map(target => target.targetId));
  return pages.filter(page => page.type === 'page' && scoped.has(page.id))
    .map(({ id, title, url, faviconUrl }) => ({ id, title, url, favicon: /^https?:/.test(faviconUrl ?? '') ? faviconUrl : '' }));
}

async function newTab(context, value) {
  const url = value === undefined ? 'about:blank' : httpUrl(value);
  const { targetId } = await devToolsCommand(await browserSocket(), 'Target.createTarget', {
    url, browserContextId: context,
  });
  return targetId;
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

function httpUrl(value) {
  const url = new URL(value);
  if (!['http:', 'https:'].includes(url.protocol)) throw new Error('Enter an HTTP or HTTPS address.');
  return url.href;
}

async function action(body, context) {
  const { action, id, value } = body;
  if (action === 'start') {
    try { await startBrowser(); }
    catch { throw new Error('Chromium could not start. See /workspace/.browser/browser.log in the project.'); }
    return {};
  }
  if (action === 'new') {
    return { id: await newTab(context, value) };
  }
  if (!/^[a-f0-9]{32}$/i.test(id ?? '') || !(await tabs(context)).some(page => page.id === id)) {
    throw new Error('This tab is no longer available.');
  }
  switch (action) {
    case 'activate':
      await browserRequest('/json/activate/' + id);
      return {};
    case 'close':
      // Chromium exits when its last tab closes, which would also end the
      // agents' session, so a blank tab takes the closed tab's place.
      if ((await tabs(context)).length === 1) await newTab(context);
      await browserRequest('/json/close/' + id);
      return {};
    case 'navigate': {
      const result = await command(id, 'Page.navigate', { url: httpUrl(value) });
      if (result.errorText) throw new Error(result.errorText);
      return {};
    }
    case 'reload':
      return command(id, 'Page.reload');
    case 'screenshot': {
      const { data } = await command(id, 'Page.captureScreenshot', { format: 'png' });
      await saveScreenshot(data);
      return { data };
    }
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

// ---- Authorization ---------------------------------------------------------

function loopback(request) {
  const address = request.socket.remoteAddress ?? '';
  return address === '127.0.0.1' || address === '::1' || address === '::ffff:127.0.0.1';
}

// A ticket is "<expiry ms>.<nonce>.<scope>.<signature>", good for
// one connection before its expiry.
const usedTickets = new Map();
function validTicket(ticket) {
  if (!token.length || typeof ticket !== 'string') return false;
  const parts = ticket.split('.');
  if (parts.length !== 4) return false;
  const [expires, nonce, scope, signature] = parts;
  if (!/^[A-Z2-7]{26}$/.test(nonce) || !/^[0-9a-f]{64}$/.test(scope)) return false;
  const expiry = Number(expires);
  if (!Number.isInteger(expiry) || expiry < Date.now() || expiry > Date.now() + 120_000) return false;
  const expected = createHmac('sha256', token).update(`ws:${expires}.${nonce}.${scope}`).digest('hex');
  const given = Buffer.from(signature);
  if (given.length !== expected.length || !timingSafeEqual(given, Buffer.from(expected))) return false;
  for (const [used, until] of usedTickets) if (until < Date.now()) usedTickets.delete(used);
  if (usedTickets.has(ticket)) return false;
  usedTickets.set(ticket, expiry);
  return scope;
}

function authorizedHttp(request) {
  if (loopback(request)) return true;
  const given = Buffer.from(String(request.headers['x-browser-token'] ?? ''));
  return token.length > 0 && given.length === token.length && timingSafeEqual(given, token);
}

// ---- WebSocket framing -----------------------------------------------------

// Server-issued DevTools command ids; replies to them are not forwarded.
const serverIds = 1e9;
// Screencast frames on the wire to a viewer at once.
const fastFrameWindow = 3;
// ---- Tab discovery ----------------------------------------------------------

// Chromium reports tab changes on its browser-level socket; one connection
// serves every viewer, and the list is pushed only when it changes.
const viewers = new Set();
let discovery;
let discovering = false;
let publishTimer;
let publishVersion = 0;

async function publishTabs() {
  const version = ++publishVersion;
  const viewersByContext = Map.groupBy([...viewers].filter(viewer => viewer.session?.context), viewer => viewer.session.context);
  await Promise.all([...viewersByContext].map(async ([context, group]) => {
    const list = await tabs(context).catch(() => undefined);
    if (version !== publishVersion) return;
    const encoded = JSON.stringify(list ?? null);
    for (const viewer of group) {
      if (viewer.session?.context !== context || viewer.lastTabs === encoded) continue;
      viewer.lastTabs = encoded;
      viewer.send({ t: 'tabs', tabs: list ?? [], down: !list });
    }
  }));
}

function schedulePublish() {
  clearTimeout(publishTimer);
  publishTimer = setTimeout(() => void publishTabs(), 100);
}

async function ensureDiscovery() {
  if (discovery || discovering || !viewers.size) return;
  discovering = true;
  try {
    const { webSocketDebuggerUrl } = await (await browserRequest('/json/version')).json();
    if (!viewers.size) return;
    const socket = new WebSocket(webSocketDebuggerUrl);
    discovery = socket;
    socket.onopen = () => socket.send(JSON.stringify({ id: 1, method: 'Target.setDiscoverTargets', params: { discover: true } }));
    socket.onmessage = ({ data }) => {
      if (/"method":"Target\.target(Created|Destroyed|InfoChanged)"/.test(String(data).slice(0, 80))) schedulePublish();
    };
    socket.onclose = socket.onerror = () => {
      if (discovery !== socket) return;
      discovery = undefined;
      schedulePublish();
    };
    schedulePublish();
  } catch { /* Chromium is not running yet; a start retries. */ }
  finally { discovering = false; }
}

// ---- Viewers ----------------------------------------------------------------

// The drawer controls its attached page. Browser-level commands could use
// the same DevTools connection to reach targets in a different context.
const drawerMethods = new Set([
  'Emulation.setDeviceMetricsOverride', 'Emulation.setFocusEmulationEnabled',
  'Input.dispatchKeyEvent', 'Input.dispatchMouseEvent', 'Input.insertText',
  'Inspector.enable', 'Page.enable', 'Page.getNavigationHistory',
  'Page.handleJavaScriptDialog', 'Page.startScreencast', 'Page.stopLoading', 'Page.stopScreencast',
  'Runtime.callFunctionOn', 'Runtime.evaluate', 'Runtime.releaseObject',
]);

class Viewer {
  constructor(socket, head, scope) {
    this.scope = scope;
    this.socket = socket;
    this.closed = false;
    this.page = undefined;
    this.generation = 0;
    this.held = [];
    this.inFlight = 0;
    this.sentAt = [];
    this.ackMs = 0;
    this.lastLinkReport = 0;
    this.nextId = serverIds;
    viewers.add(this);
    socket.setTimeout(75_000, () => socket.destroy());
    socket.on('error', () => socket.destroy());
    socket.on('close', () => this.close());
    socket.on('drain', () => this.flush());
    this.pings = setInterval(() => { if (!this.closed) writeFrame(socket, 9, Buffer.alloc(0)); }, 25_000);
    readMessages(socket, head, (opcode, payload) => this.receive(opcode, payload));
    this.send({ t: 'hello' });
    void ensureDiscovery();
  }

  send(value) {
    if (!this.closed && !this.socket.destroyed) writeFrame(this.socket, 1, Buffer.from(JSON.stringify(value)));
  }

  // How long the viewer takes to acknowledge a frame is the link's round trip
  // plus the time to carry it; the viewer lowers quality when it grows.
  reportLink() {
    const now = Date.now();
    if (now - this.lastLinkReport < 500) return;
    this.lastLinkReport = now;
    this.send({ t: 'link', ackMs: Math.round(this.ackMs) });
  }

  receive(opcode, payload) {
    lastActivity = Date.now();
    if (opcode === 2 && payload.length === 0) {
      const sent = this.sentAt.shift();
      if (sent === undefined) return;
      const elapsed = Date.now() - sent;
      this.ackMs = this.ackMs ? this.ackMs * 0.7 + elapsed * 0.3 : elapsed;
      this.reportLink();
      this.inFlight--;
      return this.flush();
    }
    let message;
    try { message = JSON.parse(payload.toString()); } catch { return; }
    if (message.op === 'cdp') this.forward(message.m);
    else if (message.op === 'attach') void this.attach(message.tab);
    else if (message.op === 'detach') this.detach();
    else if (message.op === 'rpc') void this.rpc(message);
  }

  async rpc({ rid, name, args }) {
    try {
      let result;
      if (name === 'ports') result = await ports();
      else if (name === 'action' && args?.action === 'start') {
        result = await action(args);
        if (this.closed) return;
        if (this.session !== browserSessions.get(this.scope) || !this.session) {
          if (this.session) releaseBrowserSession(this.scope, this.session);
          this.detach();
          this.session = browserSession(this.scope);
          this.session.viewers++;
          clearTimeout(this.session.timer);
        }
        await this.session.ready;
        this.lastTabs = undefined;
        void ensureDiscovery();
        schedulePublish();
      } else if (!this.session?.context) {
        throw new Error('Start the browser before accessing its tabs.');
      } else if (name === 'tabs') result = await tabs(this.session.context);
      else if (name === 'action') {
        result = await action(args ?? {}, this.session.context);
        schedulePublish();
      } else throw new Error('Unknown request.');
      this.send({ t: 'rpc', rid, ok: true, result });
    } catch (error) {
      const text = error.message === 'fetch failed' ? 'Chromium is offline. Choose Try again to start it.' : error.message;
      this.send({ t: 'rpc', rid, ok: false, error: text });
    }
  }

  async attach(tab) {
    this.detach();
    const generation = ++this.generation;
    const available = this.session?.context && typeof tab === 'string' && /^[a-f0-9]{32}$/i.test(tab) &&
      (await tabs(this.session?.context).catch(() => [])).some(page => page.id === tab);
    if (generation !== this.generation) return;
    if (!available) return this.send({ t: 'attached', tab, error: 'This tab is no longer available.' });
    // Node's client sends no Origin header, so the page socket needs no
    // --remote-allow-origins change.
    const page = new WebSocket(`ws://127.0.0.1:${cdpPort}/devtools/page/${tab}`);
    this.page = page;
    this.tab = tab;
    const timeout = setTimeout(() => page.close(), 5000);
    page.onopen = () => {
      clearTimeout(timeout);
      if (generation === this.generation) this.send({ t: 'attached', tab });
      else page.close();
    };
    page.onclose = page.onerror = () => {
      clearTimeout(timeout);
      if (this.page === page) {
        this.page = undefined;
        this.send({ t: 'detached', tab });
      }
    };
    page.onmessage = ({ data }) => this.fromPage(String(data), page);
  }

  detach() {
    this.generation++;
    const page = this.page;
    this.page = undefined;
    this.held = [];
    this.tab = undefined;
    try { page?.close(); } catch { /* Already closed. */ }
  }

  forward(message) {
    if (!Number.isInteger(message?.id) || message.id <= 0 || message.id >= serverIds ||
        typeof message.method !== 'string' || (message.params && typeof message.params !== 'object')) return;
    if (!drawerMethods.has(message.method)) {
      return this.send({ t: 'cdp', m: { id: message.id, error: { message: 'Unsupported drawer command.' } } });
    }
    if (this.page?.readyState !== WebSocket.OPEN) {
      return this.send({ t: 'cdp', m: { id: message.id, error: { message: 'Not connected.' } } });
    }
    this.page.send(JSON.stringify({ id: message.id, method: message.method, params: message.params ?? {} }));
  }

  fromPage(data, page) {
    if (this.closed || page !== this.page) return;
    if (data.slice(0, 64).includes('"Page.screencastFrame"')) {
      this.held.push(JSON.parse(data).params);
      return this.flush();
    }
    if (data.startsWith('{"id":') && Number(/^\{"id":(\d+)/.exec(data)?.[1]) >= serverIds) return;
    writeFrame(this.socket, 1, Buffer.from(`{"t":"cdp","m":${data}}`));
  }

  acknowledge(frame) {
    if (this.page?.readyState === WebSocket.OPEN) {
      this.page.send(JSON.stringify({ id: this.nextId++, method: 'Page.screencastFrameAck', params: { sessionId: frame.sessionId } }));
    }
  }

  // At most frameWindow frames are on the wire; the newest waits and older
  // ones are dropped, so a slow link never builds a backlog.
  flush() {
    const frameWindow = this.ackMs > 0 && this.ackMs < 180 ? fastFrameWindow : 1;
    if (this.inFlight >= frameWindow || this.socket.writableNeedDrain) {
      // Two unacknowledged frames pause Chromium's painting until the viewer
      // catches up; anything beyond that is stale.
      while (this.held.length > 2) this.acknowledge(this.held.shift());
      return;
    }
    const frame = this.held.at(-1);
    if (!frame) return;
    for (const item of this.held) this.acknowledge(item);
    this.held = [];
    this.inFlight++;
    this.sentAt.push(Date.now());
    writeFrame(this.socket, 2, Buffer.from(frame.data, 'base64'));
  }

  close() {
    if (this.closed) return;
    this.closed = true;
    clearInterval(this.pings);
    this.detach();
    viewers.delete(this);
    if (this.session) releaseBrowserSession(this.scope, this.session);
    if (!viewers.size) {
      try { discovery?.close(); } catch { /* Already closed. */ }
      discovery = undefined;
    }
    this.socket.destroy();
  }
}

// The project-local CLI can select a context explicitly. With multiple active
// drawers it must avoid guessing which user or device the agent is helping.
async function agentContext(scope, tab) {
  if (scope) {
    const session = browserSessions.get(scope);
    if (!session) throw new Error('Open the Browser drawer in the same browser you sent the message from, then try again.');
    await session.ready;
    return session.context;
  }
  if (tab) {
    const { targetInfos } = await devToolsCommand(await browserSocket(), 'Target.getTargets');
    const target = targetInfos.find(item => item.targetId === tab && item.type === 'page');
    if (target && [...browserSessions.values()].some(session => session.context === target.browserContextId)) {
      return target.browserContextId;
    }
    throw new Error('This tab is no longer available.');
  }
  const active = [...browserSessions.values()].filter(session => session.viewers);
  if (active.length > 1) throw new Error('Multiple Browser contexts are open. Use --context with the ID copied from the intended Browser drawer.');
  if (!active.length) throw new Error('Open the Browser drawer before using the Browser CLI.');
  await active[0].ready;
  return active[0].context;
}

// ---- HTTP ------------------------------------------------------------------

const server = createServer(createBrowserHttpHandler({
  isAuthorized: authorizedHttp,
  isLoopback: loopback,
  listPorts: ports,
  listTabs: tabs,
  resolveAgentContext: agentContext,
  performAction: action,
  viewers,
  touchActivity: () => { lastActivity = Date.now(); },
}));

server.on('upgrade', (request, socket, head) => {
  lastActivity = Date.now();
  const url = new URL(request.url ?? '/', 'http://service');
  const key = request.headers['sec-websocket-key'];
  const ticket = url.searchParams.get('ticket');
  const scope = ticket ? validTicket(ticket) : loopback(request) && randomUUID();
  if (url.pathname !== '/ws' || !key || !scope) {
    socket.end('HTTP/1.1 401 Unauthorized\r\nConnection: close\r\n\r\n');
    return;
  }
  const accept = createHash('sha1').update(key + '258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64');
  socket.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${accept}\r\n\r\n`);
  new Viewer(socket, head, scope);
});

server.listen(port, process.env.BROWSER_BIND || '0.0.0.0');

// Stop Chromium after it has been idle: no viewer connected, no request to
// this service, and no other client (an agent) holding a DevTools connection.
async function stopWhenIdle() {
  try {
    const { stdout } = await run('ss', ['-H', '-tn', 'state', 'established', `( sport = :${cdpPort} )`]);
    if (stdout.trim() || viewers.size) lastActivity = Date.now();
    else if (Date.now() - lastActivity > idleLimitMs) {
      await run(launcher, ['stop']);
      lastActivity = Date.now();
    }
  } catch {}
}
setInterval(stopWhenIdle, 60_000).unref();
