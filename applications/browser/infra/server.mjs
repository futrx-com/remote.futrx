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

// The shared context is Chromium's on-disk default profile, so site storage
// survives viewer disconnects and Chromium restarts.
let sharedSession;

function browserSession() {
  if (sharedSession) return sharedSession;
  const session = { viewers: 0 };
  sharedSession = session;
  const clear = () => {
    if (sharedSession !== session) return;
    sharedSession = undefined;
    for (const viewer of viewers) {
      if (viewer.session === session) viewer.send({ t: 'tabs', tabs: [], down: true });
    }
  };
  session.ready = (async () => {
    const socket = await browserSocket();
    session.socket = socket;
    socket.onclose = clear;
    const { defaultBrowserContextId } = await devToolsCommand(await browserSocket(), 'Target.getBrowserContexts');
    if (!defaultBrowserContextId) throw new Error('Chromium did not report its default browser context.');
    session.context = defaultBrowserContextId;
    if (!(await tabs(session.context)).length) await newTab(session.context);
  })().catch(error => {
    session.socket?.close();
    clear();
    throw error;
  });
  return session;
}

function releaseBrowserSession(session) {
  if (--session.viewers) return;
  session.timer = setTimeout(() => {
    if (sharedSession === session) sharedSession = undefined;
    session.socket?.close();
  }, 120_000);
}

async function tabs(context) {
  const pages = await (await browserRequest('/json/list')).json();
  const { targetInfos } = await devToolsCommand(await browserSocket(), 'Target.getTargets');
  const scoped = new Map(targetInfos.filter(target => target.browserContextId === context).map(target => [target.targetId, target]));
  return pages.filter(page => page.type === 'page' && scoped.has(page.id))
    .map(({ id, title, url, faviconUrl }) => ({
      id, title, url, openerId: scoped.get(id).openerId,
      favicon: /^https?:/.test(faviconUrl ?? '') ? faviconUrl : '',
    }));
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
    // Keep Chromium's debugging port and the workspace editor out of discovery.
    if (!port || port === cdpPort || port === 8842 || found.has(port)) continue;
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

let closingTab = Promise.resolve();

function closeTab(context, id) {
  const close = closingTab.then(async () => {
    const list = await tabs(context);
    if (!list.some(page => page.id === id)) throw new Error('This tab is no longer available.');
    // Leave a blank tab even when multiple viewers close tabs together.
    if (list.length === 1) await newTab(context);
    await browserRequest('/json/close/' + id);
    return {};
  });
  closingTab = close.catch(() => {});
  return close;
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
  if (action === 'close') return closeTab(context, id);
  if (!/^[a-f0-9]{32}$/i.test(id ?? '') || !(await tabs(context)).some(page => page.id === id)) {
    throw new Error('This tab is no longer available.');
  }
  switch (action) {
    case 'showDesktopTab':
      await browserRequest('/json/activate/' + id);
      return {};
    case 'activate':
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

// A ticket is "<expiry ms>.<nonce>.<viewer ID>.<signature>", good for
// one connection before its expiry.
const usedTickets = new Map();
function validTicket(ticket) {
  if (!token.length || typeof ticket !== 'string') return false;
  const parts = ticket.split('.');
  if (parts.length !== 4) return false;
  const [expires, nonce, viewerId, signature] = parts;
  if (!/^[A-Z2-7]{26}$/.test(nonce) || !/^[0-9a-f]{64}$/.test(viewerId)) return false;
  const expiry = Number(expires);
  if (!Number.isInteger(expiry) || expiry < Date.now() || expiry > Date.now() + 120_000) return false;
  const expected = createHmac('sha256', token).update(`ws:${expires}.${nonce}.${viewerId}`).digest('hex');
  const given = Buffer.from(signature);
  if (given.length !== expected.length || !timingSafeEqual(given, Buffer.from(expected))) return false;
  for (const [used, until] of usedTickets) if (until < Date.now()) usedTickets.delete(used);
  if (usedTickets.has(ticket)) return false;
  usedTickets.set(ticket, expiry);
  return viewerId;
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
  const session = sharedSession;
  if (!session?.context) return;
  const list = await tabs(session.context).catch(() => undefined);
  if (version !== publishVersion || session !== sharedSession) return;
  const encoded = JSON.stringify(list ?? null);
  for (const viewer of viewers) {
    if (viewer.session !== session || viewer.lastTabs === encoded) continue;
    viewer.lastTabs = encoded;
    viewer.send({ t: 'tabs', tabs: list ?? [], down: !list });
  }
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

// A page has one layout viewport. The latest attachment controls the viewport.
// Other viewers remember their size for handoff.
let nextViewportOrder = 0;
function viewportOwner(tab) {
  let owner;
  for (const viewer of viewers) {
    if (viewer.tab !== tab || !viewer.viewport || viewer.page?.readyState !== WebSocket.OPEN) continue;
    if (!owner || viewer.viewportOrder > owner.viewportOrder) owner = viewer;
  }
  return owner;
}

class Viewer {
  constructor(socket, head, viewerId) {
    this.viewerId = viewerId;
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
        if (this.session !== sharedSession || !this.session) {
          if (this.session) releaseBrowserSession(this.session);
          this.detach();
          this.session = browserSession();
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
    const viewportOrder = ++nextViewportOrder;
    const available = this.session?.context && typeof tab === 'string' && /^[a-f0-9]{32}$/i.test(tab) &&
      (await tabs(this.session?.context).catch(() => [])).some(page => page.id === tab);
    if (generation !== this.generation) return;
    if (!available) return this.send({ t: 'attached', tab, error: 'This tab is no longer available.' });
    // Node's client sends no Origin header, so the page socket needs no
    // --remote-allow-origins change.
    const page = new WebSocket(`ws://127.0.0.1:${cdpPort}/devtools/page/${tab}`);
    this.page = page;
    this.tab = tab;
    this.viewportOrder = viewportOrder;
    const timeout = setTimeout(() => page.close(), 5000);
    page.onopen = () => {
      clearTimeout(timeout);
      if (generation === this.generation) this.send({ t: 'attached', tab });
      else page.close();
    };
    page.onclose = page.onerror = () => {
      clearTimeout(timeout);
      if (this.page === page) {
        this.detach();
        this.send({ t: 'detached', tab });
      }
    };
    page.onmessage = ({ data }) => this.fromPage(String(data), page);
  }

  detach() {
    this.generation++;
    const { page, tab, viewport } = this;
    this.page = undefined;
    this.held = [];
    this.tab = undefined;
    this.viewport = undefined;
    this.viewportOrder = undefined;
    this.frameViewport = undefined;
    if (viewport && page) {
      const restore = () => {
        const owner = viewportOwner(tab);
        if (owner) owner.page.send(JSON.stringify({
          id: owner.nextId++, method: 'Emulation.setDeviceMetricsOverride', params: owner.viewport,
        }));
      };
      // Chromium clears a session's override when its socket closes.
      if (page.readyState === WebSocket.CLOSED) restore();
      else page.addEventListener('close', restore, { once: true });
    }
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
    if (message.method === 'Emulation.setDeviceMetricsOverride') {
      this.viewport = message.params ?? {};
      if (viewportOwner(this.tab) !== this) {
        return this.send({ t: 'cdp', m: { id: message.id, result: {} } });
      }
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
    const { deviceWidth: width, deviceHeight: height } = frame.metadata;
    if (this.frameViewport?.width !== width || this.frameViewport?.height !== height) {
      this.frameViewport = { width, height };
      this.send({ t: 'frame-viewport', tab: this.tab, width, height });
    }
    writeFrame(this.socket, 2, Buffer.from(frame.data, 'base64'));
  }

  close() {
    if (this.closed) return;
    this.closed = true;
    clearInterval(this.pings);
    this.detach();
    viewers.delete(this);
    if (this.session) releaseBrowserSession(this.session);
    if (!viewers.size) {
      try { discovery?.close(); } catch { /* Already closed. */ }
      discovery = undefined;
    }
    this.socket.destroy();
  }
}

// The CLI can use the sender's selected tab as its default while seeing
// every tab in the shared context.
async function sharedBrowserContext() {
  const session = sharedSession;
  if (!session) throw new Error('Open the Browser drawer before using the Browser CLI.');
  await session.ready;
  return session.context;
}

async function agentTabs(context, viewerId) {
  const list = await tabs(context);
  const selected = viewerId && [...viewers].find(viewer =>
    viewer.viewerId === viewerId && viewer.session === sharedSession && viewer.tab)?.tab;
  const index = list.findIndex(page => page.id === selected);
  if (index > 0) list.unshift(...list.splice(index, 1));
  return list;
}

// ---- HTTP ------------------------------------------------------------------

const server = createServer(createBrowserHttpHandler({
  isAuthorized: authorizedHttp,
  isLoopback: loopback,
  listPorts: ports,
  listTabs: agentTabs,
  resolveSharedBrowserContext: sharedBrowserContext,
  performAction: action,
  viewers,
  touchActivity: () => { lastActivity = Date.now(); },
}));

let desktopViewers = 0;
let lastDesktopTab;
let checkingForeground = false;
setInterval(async () => {
  if (!desktopViewers || !viewers.size || checkingForeground) return;
  checkingForeground = true;
  try {
    const pages = await (await browserRequest('/json/list')).json();
    const first = pages.find(page => page.type === 'page')?.id;
    if (first !== lastDesktopTab) {
      lastDesktopTab = first;
      schedulePublish();
    }
  } catch { /* The desktop may be starting or stopping. */ }
  finally { checkingForeground = false; }
}, 1500).unref();

async function relayDesktop(socket, head) {
  socket.on('error', () => socket.destroy());
  await startBrowser();
  if (socket.destroyed) return;
  const peer = connect('/run/remote-browser-qa/desktop.sock');
  desktopViewers++;
  socket.once('close', () => { desktopViewers--; peer.destroy(); });
  peer.on('error', () => socket.destroy());
  peer.on('close', () => socket.destroy());
  peer.on('data', data => {
    writeFrame(socket, 2, data);
    if (socket.writableNeedDrain) peer.pause();
  });
  socket.on('drain', () => peer.resume());
  peer.on('drain', () => socket.resume());
  readMessages(socket, head, (opcode, data) => {
    if (opcode === 2 && !peer.write(data)) socket.pause();
  });
}

server.on('upgrade', (request, socket, head) => {
  lastActivity = Date.now();
  const url = new URL(request.url ?? '/', 'http://service');
  const key = request.headers['sec-websocket-key'];
  const ticket = url.searchParams.get('ticket');
  const viewerId = ticket ? validTicket(ticket) : loopback(request) && randomUUID();
  const desktop = url.pathname === '/ws/desktop' && Boolean(ticket);
  if ((!desktop && url.pathname !== '/ws') || !key || !viewerId) {
    socket.end('HTTP/1.1 401 Unauthorized\r\nConnection: close\r\n\r\n');
    return;
  }
  const accept = createHash('sha1').update(key + '258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64');
  socket.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${accept}\r\n\r\n`);
  if (desktop) {
    relayDesktop(socket, head).catch(() => socket.destroy());
    return;
  }
  new Viewer(socket, head, viewerId);
});

server.listen(port, process.env.BROWSER_BIND || '0.0.0.0');

// Stop Chromium after it has been idle: no viewer connected, no request to
// this service, and no other client (an agent) holding a DevTools connection.
async function stopWhenIdle() {
  try {
    const { stdout } = await run('ss', ['-H', '-tn', 'state', 'established', `( sport = :${cdpPort} )`]);
    if (stdout.trim() || viewers.size || desktopViewers) lastActivity = Date.now();
    else if (Date.now() - lastActivity > idleLimitMs) {
      await run(launcher, ['stop']);
      lastActivity = Date.now();
    }
  } catch {}
}
setInterval(stopWhenIdle, 60_000).unref();
