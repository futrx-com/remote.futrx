#!/usr/bin/node
// Command-line control of the shared Chromium for agents. Every pointer
// movement goes through Chromium's input pipeline, so the "Agent" cursor in
// the Browser view follows along.
import { writeFile } from 'node:fs/promises';

const chrome = 'http://127.0.0.1:9222';
const usage = `Usage: browser [--tab ID] <command>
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
  scroll DY                     Scroll the page by DY pixels
  text                          Print the page's visible text
  screenshot [FILE]             Save a PNG (default /tmp/browser.png)`;

const args = process.argv.slice(2);
const tabFlag = args.indexOf('--tab');
let tabId;
if (tabFlag >= 0) [, tabId] = args.splice(tabFlag, 2);
const [command, ...rest] = args;

async function json(path, method = 'GET') {
  let response;
  try { response = await fetch(chrome + path, { method, signal: AbortSignal.timeout(5000) }); }
  catch { throw new Error('Chromium is not running. Open the Browser drawer once to start it.'); }
  if (!response.ok) throw new Error('Chromium rejected the request.');
  return response.json();
}
const pages = async () => (await json('/json/list')).filter(page => page.type === 'page');

async function session(id) {
  const socket = new WebSocket(id.startsWith('ws:') ? id : `ws://127.0.0.1:9222/devtools/page/${id}`);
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
    call: (method, params = {}) => new Promise((resolve, reject) => {
      const id = ++seq;
      waiting.set(id, { resolve, reject });
      socket.send(JSON.stringify({ id, method, params }));
    }),
    close: () => socket.close(),
  };
}

const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
let cursor = { x: 40, y: 40 };

async function evaluate(tab, expression) {
  const { result, exceptionDetails } = await tab.call('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? 'Script failed.');
  return result.value;
}

// A few intermediate moves let the viewer's cursor glide to the target.
async function moveTo(tab, x, y) {
  const steps = 6;
  for (let i = 1; i <= steps; i++) {
    const t = i / steps;
    await tab.call('Input.dispatchMouseEvent', {
      type: 'mouseMoved', x: cursor.x + (x - cursor.x) * t, y: cursor.y + (y - cursor.y) * t,
    });
    await sleep(25);
  }
  cursor = { x, y };
}

async function clickAt(tab, x, y) {
  await moveTo(tab, x, y);
  await tab.call('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
  await sleep(60);
  await tab.call('Input.dispatchMouseEvent', { type: 'mouseReleased', x, y, button: 'left', buttons: 0, clickCount: 1 });
}

// Finds an element by selector or visible text, scrolls it into view and
// returns the centre of its box in viewport coordinates.
function locate({ text, selector }) {
  return `(() => {
    const text = ${JSON.stringify(text ?? null)};
    const selector = ${JSON.stringify(selector ?? null)};
    const label = el => (el.getAttribute('aria-label') || el.placeholder || el.innerText || el.value || el.title || el.alt || '').trim().replace(/\\s+/g, ' ');
    let element;
    if (selector) element = document.querySelector(selector);
    else {
      const wanted = text.toLowerCase();
      const candidates = [...document.querySelectorAll('a,button,input,textarea,select,summary,[role=button],[role=link],[role=tab],[role=menuitem],[contenteditable],label,[onclick]')]
        .filter(el => el.getClientRects().length && label(el).toLowerCase().includes(wanted));
      element = candidates.find(el => label(el).toLowerCase() === wanted) ?? candidates[0];
    }
    if (!element) return null;
    element.scrollIntoView({ block: 'center', inline: 'center' });
    const box = element.getBoundingClientRect();
    return { x: Math.round(box.left + box.width / 2), y: Math.round(box.top + box.height / 2) };
  })()`;
}

async function target(tab, options) {
  if (options.x !== undefined) return { x: options.x, y: options.y };
  const point = await evaluate(tab, locate(options));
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

async function typeText(tab, value) {
  // Type in short bursts so the page sees input events and the viewer shows
  // text arriving instead of appearing all at once.
  for (let i = 0; i < value.length; i += 3) {
    await tab.call('Input.insertText', { text: value.slice(i, i + 3) });
    await sleep(15);
  }
}

async function main() {
  if (!command || command === 'help') return console.log(usage);
  if (command === 'tabs') {
    for (const page of await pages()) console.log(`${page.id}  ${page.title || '(untitled)'}  ${page.url}`);
    return;
  }
  if (command === 'open') {
    const url = new URL(rest[0]);
    if (!['http:', 'https:'].includes(url.protocol)) throw new Error('Enter an HTTP or HTTPS address.');
    const page = await json('/json/new?' + encodeURIComponent(url.href), 'PUT');
    return console.log(page.id);
  }
  const all = await pages();
  const page = tabId ? all.find(item => item.id === tabId) : all[0];
  if (!page) throw new Error(tabId ? 'No tab with that id.' : 'No tab is open.');
  const tab = await session(page.id);
  try {
    // Pointer events only reach a page that has focus.
    await tab.call('Page.bringToFront').catch(() => {});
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
        break;
      }
      case 'fill': {
        const split = rest.indexOf('--');
        if (split < 0) throw new Error('Put -- before the value to type.');
        const point = await target(tab, parseTarget(rest.slice(0, split)));
        await clickAt(tab, point.x, point.y);
        await sleep(80);
        // Select whatever is in the field so typing replaces it.
        await tab.call('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'a', code: 'KeyA', windowsVirtualKeyCode: 65, modifiers: process.platform === 'darwin' ? 4 : 2, commands: ['selectAll'] });
        await tab.call('Input.dispatchKeyEvent', { type: 'keyUp', key: 'a', code: 'KeyA', windowsVirtualKeyCode: 65 });
        await typeText(tab, rest.slice(split + 1).join(' '));
        break;
      }
      case 'type':
        await typeText(tab, rest.join(' '));
        break;
      case 'key':
        await press(tab, rest[0]);
        break;
      case 'scroll':
        await moveTo(tab, cursor.x, cursor.y);
        await tab.call('Input.dispatchMouseEvent', { type: 'mouseWheel', x: cursor.x, y: cursor.y, deltaX: 0, deltaY: Number(rest[0]) || 0 });
        break;
      case 'text':
        console.log(await evaluate(tab, 'document.body.innerText'));
        break;
      case 'screenshot': {
        const file = rest[0] ?? '/tmp/browser.png';
        const { data } = await tab.call('Page.captureScreenshot', { format: 'png' });
        await writeFile(file, Buffer.from(data, 'base64'));
        console.log(file);
        break;
      }
      default:
        throw new Error('Unknown command.\n' + usage);
    }
  } finally {
    tab.close();
  }
}

main().catch(error => {
  console.error(error.message);
  process.exitCode = 1;
});
