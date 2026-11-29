import { execFile } from 'node:child_process';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { connect } from 'node:net';
import { promisify } from 'node:util';

const run = promisify(execFile);
const chrome = 'http://127.0.0.1:9222';
const files = new Map([
  ['/', ['index.html', 'text/html']],
  ['/app.js', ['app.js', 'text/javascript']],
  ['/style.css', ['style.css', 'text/css']],
]);
const launcher = '/opt/remote-browser/browser-up.sh';
const idleLimitMs = 20 * 60_000;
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
    const socket = new WebSocket(`ws://127.0.0.1:9222/devtools/page/${id}`);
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
    if (!port || port === 9222 || found.has(port)) continue;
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

const server = createServer(async (request, response) => {
  lastActivity = Date.now();
  response.setHeader('X-Content-Type-Options', 'nosniff');
  response.setHeader('Referrer-Policy', 'no-referrer');
  // The application gateway preserves the authenticated app hostname. Only
  // the Remote origin for this installation may embed its browser controls.
  const host = /^browser--[a-z0-9-]+\.([a-z0-9.-]+(?::[0-9]+)?)$/i.exec(request.headers.host ?? '');
  const parent = host ? `https://${host[1]}` : "'none'";
  response.setHeader('Content-Security-Policy', "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; connect-src 'self'; frame-ancestors " + parent + "; form-action 'none'; base-uri 'none'");
  try {
    if (request.method === 'GET' && files.has(request.url)) {
      const [file, type] = files.get(request.url);
      const content = await readFile(new URL(file, import.meta.url));
      response.writeHead(200, { 'Content-Type': type + '; charset=utf-8' });
      response.end(content);
      return;
    }
    if (request.method === 'GET' && request.url === '/api/ports') return send(response, 200, await ports());
    if (request.method === 'GET' && request.url === '/api/tabs') return send(response, 200, await tabs());
    if (request.method === 'POST' && request.url === '/api/action' &&
        request.headers['content-type'] === 'application/json' &&
        !['cross-site', 'same-site'].includes(request.headers['sec-fetch-site'])) {
      let json = '';
      for await (const chunk of request) {
        json += chunk;
        if (json.length > 16_384) return send(response, 413, { error: 'Request too large.' });
      }
      return send(response, 200, await action(JSON.parse(json)));
    }
    send(response, 404, { error: 'Route not found.' });
  } catch (error) {
    const message = error.message === 'fetch failed' ? 'Chromium is offline. Choose Try again to start it.' : error.message;
    send(response, 503, { error: message });
  }
});

// The viewer's DevTools socket ends here instead of being piped through.
// Chromium paints the next screencast frame only after the previous one is
// acknowledged; acknowledging over the network capped the view at one frame
// per round trip. The server acknowledges itself, keeps at most frameWindow
// frames on the wire to the viewer, and sends them as binary JPEG instead
// of base64 JSON. When the window is full the newest frame waits and older
// ones are dropped, so lag never builds up.
const frameWindow = 3;
const maxViewerMessage = 1 << 20;
// Server-issued command ids; replies to them are not forwarded.
const serverIds = 1e9;

function writeFrame(socket, opcode, payload) {
  const length = payload.length;
  const header = Buffer.alloc(length < 126 ? 2 : length < 65536 ? 4 : 10);
  header[0] = 0x80 | opcode;
  if (length < 126) header[1] = length;
  else if (length < 65536) {
    header[1] = 126;
    header.writeUInt16BE(length, 2);
  } else {
    header[1] = 127;
    header.writeBigUInt64BE(BigInt(length), 2);
  }
  socket.cork();
  socket.write(header);
  socket.write(payload);
  socket.uncork();
}

// Reads masked browser frames and reports each complete message.
function readMessages(socket, head, onMessage) {
  let buffer = Buffer.alloc(0);
  let fragments = [];
  let fragmentBytes = 0;
  let messageOpcode = 0;
  function receive(chunk) {
    buffer = buffer.length ? Buffer.concat([buffer, chunk]) : chunk;
    while (buffer.length >= 2) {
      const fin = buffer[0] & 0x80;
      const opcode = buffer[0] & 0x0f;
      let length = buffer[1] & 0x7f;
      let offset = 2;
      if (length === 126) {
        if (buffer.length < 4) return;
        length = buffer.readUInt16BE(2);
        offset = 4;
      } else if (length === 127) {
        if (buffer.length < 10) return;
        length = Number(buffer.readBigUInt64BE(2));
        offset = 10;
      }
      if (!(buffer[1] & 0x80) || fragmentBytes + length > maxViewerMessage) return socket.destroy();
      if (buffer.length < offset + 4 + length) return;
      const mask = buffer.subarray(offset, offset + 4);
      const payload = Buffer.from(buffer.subarray(offset + 4, offset + 4 + length));
      for (let i = 0; i < payload.length; i++) payload[i] ^= mask[i & 3];
      buffer = buffer.subarray(offset + 4 + length);
      if (opcode === 8) {
        writeFrame(socket, 8, Buffer.alloc(0));
        socket.end();
        return;
      }
      if (opcode === 9) writeFrame(socket, 10, payload);
      if (opcode >= 8) continue;
      if (opcode) messageOpcode = opcode;
      fragments.push(payload);
      fragmentBytes += length;
      if (fin) {
        const message = Buffer.concat(fragments);
        fragments = [];
        fragmentBytes = 0;
        onMessage(messageOpcode, message);
      }
    }
  }
  if (head.length) receive(head);
  socket.on('data', receive);
}

server.on('upgrade', (request, socket, head) => {
  lastActivity = Date.now();
  const origin = request.headers.origin;
  const site = request.headers['sec-fetch-site'];
  const key = request.headers['sec-websocket-key'];
  const page = /^\/cdp\/([a-f0-9]{32})$/i.exec(request.url ?? '');
  if (!page || !key || !origin || !URL.canParse(origin) ||
      new URL(origin).host !== request.headers.host ||
      (site && site !== 'same-origin')) {
    socket.destroy();
    return;
  }
  socket.on('error', () => socket.destroy());
  // Node's client sends no Origin header, so the page socket needs no
  // --remote-allow-origins change.
  const chromium = new WebSocket(`ws://127.0.0.1:9222/devtools/page/${page[1]}`);
  const timeout = setTimeout(() => chromium.close(), 5000);
  let held = [];
  let inFlight = 0;
  let nextId = serverIds;

  function acknowledge(frame) {
    chromium.send(JSON.stringify({ id: nextId++, method: 'Page.screencastFrameAck', params: { sessionId: frame.sessionId } }));
  }
  function flush() {
    if (inFlight >= frameWindow) {
      // Two unacknowledged frames pause Chromium's painting until the viewer
      // catches up; anything beyond that is stale.
      while (held.length > 2) acknowledge(held.shift());
      return;
    }
    const frame = held.at(-1);
    if (!frame) return;
    for (const item of held) acknowledge(item);
    held = [];
    inFlight++;
    writeFrame(socket, 2, Buffer.from(frame.data, 'base64'));
  }

  socket.on('close', () => chromium.close());
  chromium.onclose = chromium.onerror = () => {
    clearTimeout(timeout);
    socket.destroy();
  };
  chromium.onopen = () => {
    clearTimeout(timeout);
    if (socket.destroyed) return chromium.close();
    const accept = createHash('sha1').update(key + '258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64');
    socket.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${accept}\r\n\r\n`);
    readMessages(socket, head, (opcode, payload) => {
      // An empty binary message means the viewer received a frame.
      if (opcode === 2) {
        inFlight = Math.max(0, inFlight - 1);
        flush();
      } else if (opcode === 1) chromium.send(payload.toString());
    });
  };
  chromium.onmessage = ({ data }) => {
    if (socket.destroyed) return;
    if (data.slice(0, 64).includes('"Page.screencastFrame"')) {
      held.push(JSON.parse(data).params);
      flush();
      return;
    }
    if (data.startsWith('{"id":') && Number(/^\{"id":(\d+)/.exec(data)?.[1]) >= serverIds) return;
    writeFrame(socket, 1, Buffer.from(data));
  };
});

server.listen(8856, process.env.BROWSER_BIND || '0.0.0.0');

// Stop Chromium after it has been idle: no request to this app, and no client
// (viewer tab or agent) holding a DevTools connection.
async function stopWhenIdle() {
  try {
    const { stdout } = await run('ss', ['-H', '-tn', 'state', 'established', '( sport = :9222 )']);
    if (stdout.trim()) lastActivity = Date.now();
    else if (Date.now() - lastActivity > idleLimitMs) {
      await run(launcher, ['stop']);
      lastActivity = Date.now();
    }
  } catch {}
}
setInterval(stopWhenIdle, 60_000).unref();
