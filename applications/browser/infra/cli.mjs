#!/usr/bin/node
// Command-line control of the shared Chromium for agents.
import { saveScreenshot } from './screenshot.mjs';

const cdpPort = Number(process.env.BROWSER_CDP_PORT) || 9222;
const service = `http://127.0.0.1:${Number(process.env.BROWSER_PORT) || 8856}`;
const usage = `Usage: browser [--viewer ID] [--tab ID] <command>
  tabs                          List open tabs
  open URL                      Open a URL in a new tab
  goto URL                      Navigate the tab
  elements                      List clickable and editable elements with their centres
  click X Y                     Move the cursor to a point and click
  click --text TEXT             Click the element whose text or label matches
  click --selector CSS          Click the first element matching a selector
  fill (--text TEXT | --selector CSS | X Y) -- VALUE
                                Click a field, clear it and type VALUE
  type VALUE                    Type into the focused element
  key NAME                      Press a key: Enter, Tab, Escape, Backspace, ArrowDown...
  scroll DY [X Y]               Scroll at a point (default viewport centre)
  text                          Print the page's visible text
  screenshot [NAME.png]         Save a viewport PNG under /tmp/browser
  Use --screenshot before click or fill to capture the result`;

const args = process.argv.slice(2);
function option(name) {
  const index = args.indexOf(name);
  if (index < 0) return undefined;
  if (!args[index + 1] || args[index + 1].startsWith('--')) {
    console.error(`Provide an ID after ${name}.`);
    process.exit(1);
  }
  return args.splice(index, 2)[1];
}

const tabId = option('--tab');
const viewerOption = option('--viewer');
const legacyViewerOption = option('--context');
const viewerId = viewerOption ?? legacyViewerOption ??
  process.env.REMOTE_BROWSER_VIEWER_ID ?? process.env.REMOTE_BROWSER_CONTEXT;
const capture = args[0] === '--screenshot';
if (capture) args.shift();
const [command, ...rest] = args;

async function browserApi(path, options) {
  let response;
  try { response = await fetch(service + path, { ...options, signal: AbortSignal.timeout(5000) }); }
  catch { throw new Error('Browser service is offline. Open the Browser drawer once to start it.'); }
  const result = await response.json();
  if (!response.ok) throw new Error(result.error || 'Browser service rejected the request.');
  return result;
}

function pages() {
  const query = new URLSearchParams();
  if (viewerId) {
    query.set('viewerId', viewerId);
    query.set('context', viewerId); // Older Browser services read this parameter.
  }
  if (tabId) query.set('tab', tabId);
  return browserApi('/api/tabs?' + query);
}

async function session(id) {
  const socket = new WebSocket(id.startsWith('ws:') ? id : `ws://127.0.0.1:${cdpPort}/devtools/page/${id}`);
  await new Promise((resolve, reject) => { socket.onopen = resolve; socket.onerror = () => reject(new Error('Could not attach to the tab.')); });
  let seq = 0;
  const waiting = new Map();
  socket.onmessage = ({ data }) => {
    const message = JSON.parse(data);
    const waiter = waiting.get(message.id);
    if (!waiter) return;
    waiting.delete(message.id);
    if (message.error) waiter.reject(new Error(message.error.message));
    else waiter.resolve(message.result);
  };
  return {
    id,
    call: (method, params = {}) => new Promise((resolve, reject) => {
      const id = ++seq;
      waiting.set(id, { resolve, reject });
      socket.send(JSON.stringify({ id, method, params }));
    }),
    close: () => socket.close(),
  };
}

const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
async function evaluate(tab, expression, userGesture = false) {
  const { result, exceptionDetails } = await tab.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true, userGesture });
  if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? 'Script failed.');
  return result.value;
}

async function indicateCursor(tab, type, x, y) {
  const params = new URLSearchParams({ tab: tab.id, type, x, y });
  await fetch(service + '/api/agent-cursor?' + params, {
    method: 'POST', headers: { 'X-Browser-Agent': 'cursor' }, signal: AbortSignal.timeout(500),
  }).catch(() => {});
}

async function clickAt(tab, x, y) {
  await tab.call('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
  await tab.call('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
  await tab.call('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
  await indicateCursor(tab, 'down', x, y);
}

// Finds an element by selector or visible text, scrolls it into view and
// returns the centre of its box in viewport coordinates.
function locate({ text, selector }, fill) {
  return `(() => {
    const text = ${JSON.stringify(text ?? null)};
    const selector = ${JSON.stringify(selector ?? null)};
    const fill = ${fill};
    const label = el => (el.getAttribute('aria-label') || el.placeholder || el.innerText || el.value ||
      [...(el.labels ?? [])].map(label => label.innerText).join(' ') || el.title || el.alt || '').trim().replace(/\\s+/g, ' ');
    const visible = el => el.getClientRects().length && getComputedStyle(el).visibility === 'visible' && !el.closest('[inert]');
    let element;
    if (selector) element = document.querySelector(selector);
    else {
      const wanted = text.trim().toLowerCase();
      const candidates = [...document.querySelectorAll(fill
        ? 'input,textarea,select,[contenteditable]'
        : 'a,button,input,textarea,select,summary,[role=button],[role=link],[role=tab],[role=menuitem],[contenteditable],[onclick]')]
        .filter(el => visible(el) && label(el).toLowerCase() === wanted);
      if (candidates.length > 1) throw new Error('Multiple visible elements match. Use a selector or screenshot coordinates.');
      [element] = candidates;
    }
    if (!element || !visible(element)) return null;
    element.scrollIntoView({ behavior: 'instant', block: 'nearest', inline: 'nearest' });
    const box = element.getBoundingClientRect();
    const x = (Math.max(0, box.left) + Math.min(innerWidth, box.right)) / 2;
    const y = (Math.max(0, box.top) + Math.min(innerHeight, box.bottom)) / 2;
    if (!element.contains(document.elementFromPoint(x, y))) throw new Error('The target is covered or outside the viewport.');
    return { x, y, date: element.matches('input[type=date]') };
  })()`;
}

async function target(tab, options, fill = false) {
  if (options.x !== undefined) return { x: options.x, y: options.y };
  const point = await evaluate(tab, locate(options, fill));
  if (!point) throw new Error('No matching element on the page.');
  return point;
}

function parseTarget(list) {
  const flag = name => { const i = list.indexOf(name); return i >= 0 ? list[i + 1] : undefined; };
  if (flag('--text')) return { text: flag('--text') };
  if (flag('--selector')) return { selector: flag('--selector') };
  const [x, y] = list.map(Number);
  if (Number.isFinite(x) && Number.isFinite(y)) return { x, y };
  throw new Error('Give X Y, --text or --selector.');
}

const keys = {
  Enter: [13, 'Enter', '\r'], Tab: [9, 'Tab'], Escape: [27, 'Escape'], Backspace: [8, 'Backspace'], Delete: [46, 'Delete'],
  ArrowUp: [38, 'ArrowUp'], ArrowDown: [40, 'ArrowDown'], ArrowLeft: [37, 'ArrowLeft'], ArrowRight: [39, 'ArrowRight'],
  Home: [36, 'Home'], End: [35, 'End'], PageUp: [33, 'PageUp'], PageDown: [34, 'PageDown'], Space: [32, 'Space', ' '],
};
async function press(tab, name) {
  const entry = keys[name];
  if (!entry) throw new Error('Unknown key. Use one of: ' + Object.keys(keys).join(', '));
  const [code, key, text] = entry;
  const base = { key: key === 'Space' ? ' ' : key, code: key, windowsVirtualKeyCode: code };
  await tab.call('Input.dispatchKeyEvent', { type: text ? 'keyDown' : 'rawKeyDown', ...base, ...(text && { text }) });
  await tab.call('Input.dispatchKeyEvent', { type: 'keyUp', ...base });
}

async function setDate(tab, value) {
  return evaluate(tab, `(() => {
    const field = document.activeElement;
    if (!field?.matches('input[type=date]')) return false;
    if (field.disabled || field.readOnly) throw new Error('The date field cannot be edited.');
    const value = ${JSON.stringify(value)};
    const probe = document.createElement('input');
    probe.type = 'date';
    probe.value = value;
    if (value && probe.value !== value) throw new Error('Invalid date. Use YYYY-MM-DD.');
    if (field.value !== value) {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(field, value);
      field.dispatchEvent(new Event('input', { bubbles: true, composed: true }));
      field.dispatchEvent(new Event('change', { bubbles: true }));
    }
    if (field.value !== value) throw new Error('The page rejected the date.');
    return true;
  })()`);
}

async function typeText(tab, value) {
  if (await setDate(tab, value)) return;
  await tab.call('Input.insertText', { text: value });
}

async function screenshot(tab, name) {
  const { cssVisualViewport: viewport } = await tab.call('Page.getLayoutMetrics');
  const scale = await evaluate(tab, '1 / devicePixelRatio');
  const { data } = await tab.call('Page.captureScreenshot', {
    format: 'png',
    captureBeyondViewport: false,
    clip: { x: viewport.pageX, y: viewport.pageY, width: viewport.clientWidth, height: viewport.clientHeight, scale },
  });
  console.log(await saveScreenshot(data, name));
}

async function main() {
  if (!command || command === 'help') return console.log(usage);
  if (command === 'tabs') {
    for (const page of await pages()) console.log(`${page.id}  ${page.title || '(untitled)'}  ${page.url}`);
    return;
  }
  if (command === 'open') {
    const page = await browserApi('/api/action', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ action: 'new', id: tabId, value: new URL(rest[0]).href }),
    });
    return console.log(page.id);
  }
  const all = await pages();
  const page = tabId ? all.find(item => item.id === tabId) : all[0];
  if (!page) throw new Error(tabId ? 'No tab with that id.' : 'No tab is open.');
  const tab = await session(page.id);
  try {
    // Pointer events only reach a page that has focus.
    if (!['text', 'elements'].includes(command)) await tab.call('Page.bringToFront');
    switch (command) {
      case 'goto': {
        const url = new URL(rest[0]);
        if (!['http:', 'https:'].includes(url.protocol)) throw new Error('Enter an HTTP or HTTPS address.');
        const result = await tab.call('Page.navigate', { url: url.href });
        if (result.errorText) throw new Error(result.errorText);
        break;
      }
      case 'elements':
        console.log(await evaluate(tab, `[...document.querySelectorAll('a,button,input,textarea,select,summary,[role=button],[role=link],[contenteditable]')]
          .filter(el => el.getClientRects().length).slice(0, 80).map(el => {
            const box = el.getBoundingClientRect();
            const name = (el.getAttribute('aria-label') || el.placeholder || el.innerText || el.value || el.title || '').trim().replace(/\\s+/g, ' ').slice(0, 60);
            return el.tagName.toLowerCase() + (el.type ? '[' + el.type + ']' : '') + ' "' + name + '" at ' + Math.round(box.left + box.width / 2) + ',' + Math.round(box.top + box.height / 2);
          }).join('\\n')`));
        break;
      case 'click': {
        const point = await target(tab, parseTarget(rest));
        await clickAt(tab, point.x, point.y);
        if (point.date && !await evaluate(tab, `(() => {
          const field = document.activeElement;
          if (!field.matches('input[type=date]:enabled:not([readonly])') ||
              !field.contains(document.elementFromPoint(${point.x}, ${point.y}))) return false;
          if (!field.matches(':open')) field.showPicker();
          return field.matches(':open');
        })()`, true)) throw new Error('Chromium did not open the date picker. Use fill with a YYYY-MM-DD date.');
        break;
      }
      case 'fill': {
        const split = rest.indexOf('--');
        if (split < 0) throw new Error('Put -- before the value to type.');
        const point = await target(tab, parseTarget(rest.slice(0, split)), true);
        const value = rest.slice(split + 1).join(' ');
        await clickAt(tab, point.x, point.y);
        const focused = await evaluate(tab, `(() => {
          const field = document.activeElement;
          const hit = document.elementFromPoint(${point.x}, ${point.y});
          if (!hit || !field.contains(hit)) return false;
          if (field.isContentEditable) return true;
          return field.matches('textarea:enabled:not([readonly]), input:enabled:not([readonly])') &&
            !['button','checkbox','file','hidden','image','radio','range','reset','submit','color'].includes(field.type);
        })()`);
        if (!focused) throw new Error('The target did not focus an editable field.');
        if (await setDate(tab, value)) break;
        // Select whatever is in the field so typing replaces it.
        await tab.call('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'a', code: 'KeyA', windowsVirtualKeyCode: 65, modifiers: process.platform === 'darwin' ? 4 : 2, commands: ['selectAll'] });
        await tab.call('Input.dispatchKeyEvent', { type: 'keyUp', key: 'a', code: 'KeyA', windowsVirtualKeyCode: 65 });
        if (value) await tab.call('Input.insertText', { text: value });
        else await press(tab, 'Backspace');
        break;
      }
      case 'type':
        await typeText(tab, rest.join(' '));
        break;
      case 'key':
        await press(tab, rest[0]);
        break;
      case 'scroll': {
        const dy = Number(rest[0]);
        if (!Number.isFinite(dy)) throw new Error('Give a scroll distance in pixels.');
        const { cssVisualViewport: viewport } = await tab.call('Page.getLayoutMetrics');
        const x = rest[1] === undefined ? viewport.clientWidth / 2 : Number(rest[1]);
        const y = rest[2] === undefined ? viewport.clientHeight / 2 : Number(rest[2]);
        if (!Number.isFinite(x) || !Number.isFinite(y)) throw new Error('Give valid X Y coordinates.');
        await tab.call('Input.dispatchMouseEvent', { type: 'mouseWheel', x, y, deltaX: 0, deltaY: dy });
        break;
      }
      case 'text':
        console.log(await evaluate(tab, 'document.body.innerText'));
        break;
      case 'screenshot':
        await screenshot(tab, rest[0]);
        break;
      default:
        throw new Error('Unknown command.\n' + usage);
    }
    if (capture) {
      await sleep(250);
      try {
        await screenshot(tab);
      } catch (error) {
        throw new Error(`The ${command} completed, but the screenshot failed: ${error.message}`);
      }
    }
  } finally {
    tab.close();
  }
}

main().catch(error => {
  console.error(error.message);
  process.exitCode = 1;
});
