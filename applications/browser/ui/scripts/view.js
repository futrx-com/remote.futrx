// The Browser drawer's viewer. It runs inside Remote's page, so every id and
// style is prefixed, nothing listens on the document, and it stops streaming
// while its pane is closed. The extension supplies the shared WebSocket link.
import { connectCanvasInput } from './input.js';

const TEMPLATE = `<div class="rb">
<header>
    <div class="strip">
      <div id="rb-tabs" role="tablist" aria-label="Browser tabs"></div>
      <button id="rb-new" class="icon" title="New tab (Alt+T)" aria-label="New tab">
        <svg viewBox="0 0 24 24"><path d="M12 5v14M5 12h14"/></svg>
      </button>
      <span class="spacer"></span>
      <button id="rb-fullscreen" class="icon" title="Full screen" aria-label="Full screen">
        <svg viewBox="0 0 24 24"><path d="M14 4h6v6M10 20H4v-6M20 4l-6 6M4 20l6-6"/></svg>
      </button>
    </div>
    <div class="toolbar">
      <div class="pill">
        <button id="rb-back" class="icon" title="Back" aria-label="Back">
          <svg viewBox="0 0 24 24"><path d="M19 12H5M11 18l-6-6 6-6"/></svg>
        </button>
        <button id="rb-forward" class="icon" title="Forward" aria-label="Forward">
          <svg viewBox="0 0 24 24"><path d="M5 12h14M13 6l6 6-6 6"/></svg>
        </button>
      </div>
      <div class="pill">
        <button id="rb-reload" class="icon" title="Reload" aria-label="Reload">
          <svg class="reload" viewBox="0 0 24 24"><path d="M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7"/></svg>
          <svg class="stop" viewBox="0 0 24 24"><path d="M6 6l12 12M18 6 6 18"/></svg>
        </button>
      </div>
      <form id="rb-navigate" autocomplete="off">
        <img id="rb-site-icon" alt="" hidden>
        <input id="rb-address" type="text" spellcheck="false" aria-label="Address or search query" placeholder="Search or enter address">
        <button id="rb-go" class="icon" type="submit" title="Go" aria-label="Go">
          <svg viewBox="0 0 24 24"><path d="M7 17 17 7M8 7h9v9"/></svg>
        </button>
      </form>
      <details id="rb-ports" class="pill">
        <summary class="icon" aria-label="Local web servers" title="Local web servers">
          <svg viewBox="0 0 24 24"><rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/><path d="M7 7h.01M7 17h.01"/></svg>
        </summary>
        <div id="rb-port-list" class="menu-items"></div>
      </details>
      <details id="rb-menu" class="pill">
        <summary class="icon" aria-label="Browser actions" title="Browser actions">
          <svg viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.2"/><circle cx="12" cy="12" r="1.2"/><circle cx="19" cy="12" r="1.2"/></svg>
        </summary>
        <div class="menu-items">
          <button id="rb-find">Find in page</button>
          <button id="rb-capture">Save screenshot</button>
          <button id="rb-history">Tab history</button>
          <button id="rb-reconnect">Reconnect</button>
        </div>
      </details>
    </div>
    <div id="rb-progress" hidden></div>
  </header>
  <main id="rb-stage">
    <canvas id="rb-screen" tabindex="0" aria-label="Page content" hidden></canvas>
    <form id="rb-date-picker" popover aria-label="Choose date">
      <input id="rb-date-value" type="date" aria-label="Date">
      <button type="submit">Apply</button>
      <button id="rb-date-cancel" type="button">Cancel</button>
    </form>
    <div id="rb-agent-cursor" aria-hidden="true" hidden>
      <svg viewBox="0 0 24 24"><path d="M5 3l14 7.5-6 1.8-2.2 6.2z"/></svg>
      <span>Agent</span>
    </div>
    <section id="rb-blank" hidden>
      <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18"/></svg>
      <p>Search or enter an address above.</p>
    </section>
    <section id="rb-welcome">
      <p id="rb-welcome-text">Connecting to the browser…</p>
      <button id="rb-connect" hidden>Try again</button>
    </section>
    <aside id="rb-panel" hidden aria-label="Browser tools">
      <button id="rb-dismiss" class="icon" aria-label="Close browser tools">
        <svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6 6 18"/></svg>
      </button>
      <form id="rb-find-form" hidden>
        <input id="rb-query" aria-label="Find in page" placeholder="Find in page" required>
        <button>Find next</button>
      </form>
      <div id="rb-history-list" hidden></div>
    </aside>
  </main>
  <footer id="rb-message" role="status"></footer>
</div>`;

export function mountBrowserView(host, { openLink, setStatus }) {
host.innerHTML = TEMPLATE;
const root = host.querySelector('.rb');
const el = id => root.querySelector('#rb-' + id);
const address = el('address');
const message = el('message');
const canvas = el('screen');
const stage = el('stage');
const mac = /Mac|iPhone|iPad/.test(navigator.platform);
let link;
const api = (name, args) => link.rpc(name, args);
// False while the pane is closed or the tab is hidden: nothing streams then.
let visible = !document.hidden;
let active;
let connected = false;
let pages = [];
let input;
// Chromium lists tabs by recent use; the strip keeps the order they opened in.
let order = [];
// Tabs the app has already seen. Chromium lists a newly opened tab first
// for a moment even when it opens in the background.
const known = new Set();
// A link opened with Cmd/Ctrl-click or middle-click: the tab it creates is
// brought to the front, and the choice holds while Chromium catches up.
let linkOpenedAt = 0;
let pinned;
let refreshVersion = 0;
let frontmostTimer;

// One DevTools session on the active tab. Chromium paints the page into
// screencast frames sized to this pane, so its own window chrome and
// infobars never reach the view. Overrides end with the session.
// Frames follow Chromium's real device scale, which the launcher sets to 2x;
// maxWidth/maxHeight scale them down for 1x displays.
const CAST = {
  low: { quality: 35, maxEdge: 480, density: 0.75 },
  sharp: { quality: 80, maxEdge: Infinity, density: 2 },
};

const screen = {
  lowBandwidth: true,
  fastSamples: 0,
  pixelRatio: 1,
  id: undefined,
  attached: false,
  generation: 0,
  resizeVersion: 0,
  seq: 0,
  pending: new Map(),
  loading: false,

  attach(id) {
    if (id === this.id) return;
    this.detach();
    if (!id || !visible || !link.attach(id)) return;
    this.id = id;
  },

  onAttached(id, error) {
    if (id !== this.id) return;
    if (error) {
      this.reset();
      message.textContent = error;
      return;
    }
    this.attached = true;
    message.textContent = '';
    void this.call('Page.enable').catch(() => {});
    void this.call('Inspector.enable').catch(() => {});
    void this.call('Emulation.setFocusEmulationEnabled', { enabled: true }).catch(() => {});
    void this.start();
    void this.syncHistory();
  },

  reset() {
    closeDatePicker();
    this.generation++;
    this.id = undefined;
    this.attached = false;
    input?.cancelMomentum();
    for (const { reject } of this.pending.values()) reject(new Error('Tab closed.'));
    this.pending.clear();
    setLoading(false);
    agentCursor.hide();
  },

  detach() {
    if (this.id) link?.detach();
    this.reset();
  },

  call(method, params = {}) {
    const id = ++this.seq;
    if (!this.attached || !link.cdp({ id, method, params })) {
      return Promise.reject(new Error('Not connected.'));
    }
    return new Promise((resolve, reject) => this.pending.set(id, { resolve, reject }));
  },

  async start() {
    if (!this.attached) return;
    const generation = this.generation;
    const resizeVersion = ++this.resizeVersion;
    const { width, height } = stage.getBoundingClientRect();
    if (width < 1 || height < 1) return;
    const scale = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(width * scale);
    canvas.height = Math.round(height * scale);
    try {
      await this.call('Emulation.setDeviceMetricsOverride', {
        width: Math.round(width), height: Math.round(height), deviceScaleFactor: scale, mobile: false,
      });
      if (generation !== this.generation || resizeVersion !== this.resizeVersion) return;
      this.pixelRatio = scale;
      await this.restartCast();
    } catch { /* The session closed while resizing. */ }
  },

  async restartCast() {
    const { quality, maxEdge, density } = CAST[this.lowBandwidth ? 'low' : 'sharp'];
    const scale = Math.min(1, maxEdge / Math.max(canvas.width, canvas.height), density / this.pixelRatio);
    // Both commands travel in order on the same socket, with no round trip between them.
    await Promise.all([
      this.call('Page.stopScreencast'),
      this.call('Page.startScreencast', {
        format: 'jpeg', quality,
        maxWidth: Math.max(1, Math.round(canvas.width * scale)),
        maxHeight: Math.max(1, Math.round(canvas.height * scale)),
      }),
    ]);
  },

  measureLink(ackMs) {
    this.fastSamples = ackMs < 180 ? this.fastSamples + 1 : 0;
    const lowBandwidth = this.lowBandwidth ? this.fastSamples < 3 : ackMs > 450;
    if (lowBandwidth === this.lowBandwidth) return;
    this.lowBandwidth = lowBandwidth;
    if (this.attached) void this.restartCast().catch(() => {});
  },

  async syncHistory() {
    try {
      const { currentIndex, entries } = await this.call('Page.getNavigationHistory');
      el('back').disabled = currentIndex <= 0;
      el('forward').disabled = currentIndex >= entries.length - 1;
    } catch { /* The session closed. */ }
  },

  receive(message) {
    if (message.id) {
      const waiter = this.pending.get(message.id);
      this.pending.delete(message.id);
      if (message.error) waiter?.reject(new Error(message.error.message));
      else waiter?.resolve(message.result);
      return;
    }
    const { method, params } = message;
    if (method === 'Page.frameStartedLoading' || method === 'Page.frameStoppedLoading') {
      setLoading(method === 'Page.frameStartedLoading');
    } else if (method === 'Page.frameNavigated' && !params.frame.parentId) {
      closeDatePicker();
      const page = pages.find(item => item.id === this.id);
      if (page) page.url = params.frame.url;
      render();
      void this.syncHistory();
    } else if (method === 'Inspector.targetCrashed') {
      setLoading(false);
      message.textContent = 'This page crashed. Reload to try again.';
    } else if (method === 'Page.navigatedWithinDocument') {
      void this.syncHistory();
    } else if (method === 'Page.javascriptDialogOpening') {
      const accept = params.type === 'alert' ? (alert(params.message), true)
        : params.type === 'prompt' ? prompt(params.message, params.defaultPrompt) : confirm(params.message);
      void this.call('Page.handleJavaScriptDialog', {
        accept: accept !== null && accept !== false,
        ...(typeof accept === 'string' && { promptText: accept }),
      }).catch(() => {});
    }
  },
};

// Only explicit agent input is displayed as an agent cursor.
const agentCursor = {
  element: el('agent-cursor'),
  timer: undefined,

  move({ type, x, y }) {
    if (!screen.attached || !Number.isFinite(x) || !Number.isFinite(y)) return;
    const { element } = this;
    element.hidden = false;
    element.style.transform = `translate(${Number(x)}px, ${Number(y)}px)`;
    if (type === 'down') {
      element.classList.remove('click');
      void element.offsetWidth;
      element.classList.add('click');
    }
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.hide(), 4000);
  },

  hide() {
    clearTimeout(this.timer);
    this.element.hidden = true;
  },
};

// Only the newest frame is decoded; frames that arrive while one is
// decoding replace each other instead of queueing behind it.
let nextFrame;
let decoding = false;
async function draw(data) {
  nextFrame = { data, generation: screen.generation };
  if (decoding) return;
  decoding = true;
  while (nextFrame) {
    const frame = nextFrame;
    nextFrame = undefined;
    try {
      const image = await createImageBitmap(new Blob([frame.data], { type: 'image/jpeg' }));
      if (frame.generation === screen.generation) canvas.getContext('2d').drawImage(image, 0, 0, canvas.width, canvas.height);
      image.close();
    } catch { /* A truncated frame; the next one replaces it. */ }
  }
  decoding = false;
}

function setLoading(on) {
  screen.loading = on;
  el('progress').hidden = !on;
  el('reload').classList.toggle('loading', on);
  el('reload').title = el('reload').ariaLabel = on ? 'Stop' : 'Reload';
}

let resizeTimer;
const sizeObserver = new ResizeObserver(() => {
  const { width, height } = stage.getBoundingClientRect();
  const shown = width >= 1 && height >= 1 && !document.hidden;
  if (shown !== visible) {
    visible = shown;
    // A closed pane stops its live view; opening it again resumes.
    if (!visible) screen.detach();
    else screen.attach(active);
    return;
  }
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => screen.start(), 120);
});
sizeObserver.observe(stage);
const onVisibility = () => {
  const { width, height } = stage.getBoundingClientRect();
  const shown = width >= 1 && height >= 1 && !document.hidden;
  if (shown === visible) return;
  visible = shown;
  if (!visible) screen.detach();
  else screen.attach(active);
};
document.addEventListener('visibilitychange', onVisibility);

// Input: pane coordinates equal page CSS pixels because the page viewport
// is overridden to the pane size.
function modifiers(event) {
  const meta = mac ? event.metaKey : false;
  return (event.altKey ? 1 : 0) | (event.ctrlKey || meta ? 2 : 0) | (!mac && event.metaKey ? 4 : 0) | (event.shiftKey ? 8 : 0);
}
function point(event) {
  const box = canvas.getBoundingClientRect();
  return { x: event.clientX - box.left, y: event.clientY - box.top, modifiers: modifiers(event) };
}
const datePicker = el('date-picker');
const dateValue = el('date-value');
let dateTarget;

function closeDatePicker() {
  const target = dateTarget;
  dateTarget = undefined;
  datePicker.hidePopover();
  if (target?.generation === screen.generation) {
    void screen.call('Runtime.releaseObject', { objectId: target.objectId }).catch(() => {});
  }
}

async function openDatePicker(event) {
  const { x, y } = point(event);
  const { clientX, clientY } = event;
  const generation = screen.generation;
  let objectId;
  try {
    const { result } = await screen.call('Runtime.evaluate', {
      expression: `(() => {
        const field = document.activeElement;
        return field.matches('input[type=date]:enabled:not([readonly])') &&
          field.contains(document.elementFromPoint(${x}, ${y})) ? field : null;
      })()`,
    });
    objectId = result.objectId;
    if (!objectId || generation !== screen.generation || document.activeElement !== canvas) return;
    const { result: { value: field } } = await screen.call('Runtime.callFunctionOn', {
      objectId,
      functionDeclaration: `function () {
        return { value: this.value, min: this.min, max: this.max, step: this.step, open: this.matches(':open') };
      }`,
      returnByValue: true,
    });
    if (generation !== screen.generation || document.activeElement !== canvas || !field) return;
    if (field.open) {
      const escape = { key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 };
      void screen.call('Input.dispatchKeyEvent', { type: 'rawKeyDown', ...escape }).catch(() => {});
      void screen.call('Input.dispatchKeyEvent', { type: 'keyUp', ...escape }).catch(() => {});
    }
    closeDatePicker();
    dateTarget = { objectId, generation };
    for (const name of ['value', 'min', 'max', 'step']) dateValue[name] = field[name];
    datePicker.style.left = Math.max(8, Math.min(clientX, window.innerWidth - 300)) + 'px';
    datePicker.style.top = Math.max(8, Math.min(clientY + 8, window.innerHeight - 64)) + 'px';
    datePicker.showPopover();
    dateValue.focus();
    try { dateValue.showPicker(); } catch { /* The visible date input can also open its picker directly. */ }
  } catch { /* The page navigated or disconnected. */ }
  finally {
    if (objectId && generation === screen.generation && dateTarget?.objectId !== objectId) {
      void screen.call('Runtime.releaseObject', { objectId }).catch(() => {});
    }
  }
}

datePicker.addEventListener('toggle', () => {
  if (!datePicker.matches(':popover-open')) closeDatePicker();
});
el('date-cancel').onclick = () => { closeDatePicker(); canvas.focus(); };
datePicker.addEventListener('submit', async event => {
  event.preventDefault();
  const target = dateTarget;
  if (!target) return;
  try {
    const { result } = await screen.call('Runtime.callFunctionOn', {
      objectId: target.objectId,
      functionDeclaration: `function (value) {
        if (!this.isConnected || !this.matches('input[type=date]:enabled:not([readonly])')) return false;
        if (this.value === value) return true;
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(this, value);
        this.dispatchEvent(new Event('input', { bubbles: true, composed: true }));
        this.dispatchEvent(new Event('change', { bubbles: true }));
        return this.value === value;
      }`,
      arguments: [{ value: dateValue.value }],
      returnByValue: true,
    });
    if (dateTarget !== target) return;
    if (!result.value) throw new Error('Date rejected.');
    closeDatePicker();
    canvas.focus();
  } catch {
    if (dateTarget === target) {
      closeDatePicker();
      message.textContent = 'Could not set the date on this page.';
    }
  }
});

let cursorTimer = 0;
async function updateCursor(event) {
  if (Date.now() - cursorTimer < 120) return;
  cursorTimer = Date.now();
  const { x, y } = point(event);
  try {
    const { result } = await screen.call('Runtime.evaluate', {
      expression: `(() => { const node = document.elementFromPoint(${x}, ${y}); return node ? getComputedStyle(node).cursor : 'auto'; })()`,
      returnByValue: true,
    });
    const value = String(result.value);
    canvas.style.cursor = /^[a-z-]+$/.test(value) && value !== 'auto' ? value : 'default';
  } catch { /* Page busy. */ }
}

input = connectCanvasInput({
  canvas,
  screen,
  point,
  modifiers,
  mac,
  address,
  reload: el('reload'),
  back: el('back'),
  forward: el('forward'),
  openDatePicker,
  updateCursor,
  onLinkOpened: () => { linkOpenedAt = Date.now(); },
  onCopyError: () => { message.textContent = 'Copy is unavailable in this view.'; },
});

function hostOf(url) {
  try { return new URL(url).host.replace(/^www\./, ''); } catch { return url; }
}

function tabIcon(page) {
  if (page.favicon) {
    const image = document.createElement('img');
    image.src = page.favicon;
    image.alt = '';
    image.onerror = () => image.replaceWith(tabIcon({}));
    return image;
  }
  const dot = document.createElement('span');
  dot.className = 'dot';
  dot.innerHTML = '<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18"/></svg>';
  return dot;
}

const tabRows = new Map();

function createTabRow(id) {
  const row = document.createElement('div');
  const tab = document.createElement('button');
  tab.type = 'button';
  tab.role = 'tab';
  tab.className = 'title';
  tab.onclick = () => perform('activate', id);

  const close = document.createElement('button');
  close.type = 'button';
  close.className = 'icon close';
  close.innerHTML = '<svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6 6 18"/></svg>';
  close.onclick = () => perform('close', id);
  row.append(tabIcon({}), tab, close);
  return { row, tab, close, favicon: '' };
}

function renderTabs() {
  const list = el('tabs');
  const current = new Set(pages.map(page => page.id));
  for (const [id, { row }] of tabRows) {
    if (current.has(id)) continue;
    row.remove();
    tabRows.delete(id);
  }
  // Keep buttons mounted during focus changes and tab updates. Replacing a
  // pressed button before pointerup prevents the browser from firing click.
  let next = list.firstElementChild;
  for (const page of pages) {
    let entry = tabRows.get(page.id);
    if (!entry) {
      entry = createTabRow(page.id);
      tabRows.set(page.id, entry);
    }
    const { row, tab, close } = entry;
    const selected = page.id === active;
    row.className = selected ? 'tab active' : 'tab';
    tab.ariaSelected = String(selected);
    const title = page.url === 'about:blank' ? 'New tab' : page.title || hostOf(page.url);
    if (tab.textContent !== title) {
      tab.textContent = title;
      tab.title = title;
      close.ariaLabel = 'Close ' + title;
    }
    const favicon = page.favicon || '';
    if (entry.favicon !== favicon) {
      entry.favicon = favicon;
      row.firstElementChild.replaceWith(tabIcon(page));
    }
    if (row !== next) list.insertBefore(row, next);
    next = row.nextElementSibling;
  }
}

function render() {
  const selected = pages.find(page => page.id === active);
  renderTabs();
  const blank = !selected || selected.url === 'about:blank';
  if (document.activeElement !== address) address.value = blank ? '' : hostOf(selected.url);
  el('site-icon').hidden = blank || !selected.favicon;
  if (selected?.favicon && el('site-icon').getAttribute('src') !== selected.favicon) el('site-icon').src = selected.favicon;
  el('blank').hidden = !connected || !blank;
  canvas.hidden = !connected || !selected;
  for (const id of ['reload', 'find', 'capture', 'history']) el(id).disabled = !active;
  if (!active) el('back').disabled = el('forward').disabled = true;
  el('new').disabled = address.disabled = !connected;
}

async function refresh() {
  const version = ++refreshVersion;
  const current = await api('tabs');
  if (version === refreshVersion) updateTabs(current);
}

function updateTabs(current) {
  if (!connected) return;
  ++refreshVersion;
  const previous = active;
  let frontmost = current[0]?.id;
  const added = known.size ? current.filter(page => !known.has(page.id)).map(page => page.id) : [];
  for (const page of current) known.add(page.id);
  if (added.length && Date.now() - linkOpenedAt < 3000) {
    pinned = { id: added[0], until: Date.now() + 2000 };
    void api('action', { action: 'activate', id: pinned.id }).catch(() => {});
  } else if (added.includes(frontmost) && current.some(page => page.id === previous)) {
    // Chromium lists any new tab first for a moment, even one opened in the
    // background; it only takes over if it is still frontmost next time.
    frontmost = previous;
    clearTimeout(frontmostTimer);
    frontmostTimer = setTimeout(() => {
      if (connected && visible) void refresh().catch(() => {});
    }, 600);
  }
  if (pinned && Date.now() < pinned.until && current.some(page => page.id === pinned.id)) frontmost = pinned.id;
  active = frontmost;
  screen.attach(active);
  order = order.filter(id => current.some(page => page.id === id));
  for (const page of [...current].reverse()) if (!order.includes(page.id)) order.push(page.id);
  current.sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id));
  if (active !== previous || JSON.stringify(pages) !== JSON.stringify(current)) {
    pages = current;
    render();
  }
}

function showConnection(label, detail, retry = false) {
  setStatus?.({ label, active: connected });
  el('welcome').hidden = connected;
  el('welcome-text').textContent = detail;
  el('connect').hidden = !retry;
  render();
}

async function startBrowser(connection) {
  try {
    await connection.rpc('action', { action: 'start' });
    const current = await connection.rpc('tabs');
    if (connection !== link || !connection.open) return;
    connected = true;
    updateTabs(current);
    showConnection('Connected', '');
    if (!pages.length) await perform('new');
  } catch (error) {
    if (connection !== link || !connection.open) return;
    showConnection('Not connected', error.message, true);
  }
}

function connect() {
  link?.close();
  link = openLink({
    onState(state, error) {
      if (state === 'open') return;
      connected = false;
      ++refreshVersion;
      screen.reset();
      screen.lowBandwidth = true;
      screen.fastSamples = 0;
      if (state === 'error') showConnection('Reconnecting', error.message, true);
      else if (state === 'reconnecting') showConnection('Reconnecting', 'Reconnecting to the browser…', true);
      else showConnection('Connecting', 'Connecting to the browser…');
    },
    onOpen: () => void startBrowser(link),
    onTabs: (current, down) => {
      if (!connected) return;
      if (down) {
        connected = false;
        screen.reset();
        showConnection('Not connected', 'Chromium is offline.', true);
      } else updateTabs(current);
    },
    onAttached: (id, error) => screen.onAttached(id, error),
    onDetached: id => { if (id === screen.id) screen.reset(); },
    onCdp: event => { if (screen.attached) screen.receive(event); },
    onFrame: bytes => { if (screen.attached) void draw(bytes); },
    onLink: ackMs => screen.measureLink(ackMs),
    onAgentCursor: event => agentCursor.move(event),
  });
}

async function perform(action, id = active, value) {
  try {
    const result = await api('action', { action, id, value });
    message.textContent = '';
    // A tab the user asked for is theirs to see at once.
    if (result.id) known.add(result.id);
    if (['new', 'activate', 'close'].includes(action)) await refresh();
    return result;
  } catch (error) {
    message.textContent = error.message;
  }
}

address.addEventListener('focus', () => {
  const selected = pages.find(page => page.id === active);
  if (selected && selected.url !== 'about:blank') address.value = selected.url;
  address.select();
});
// The first click selects the whole address. The default press-and-release
// would place a caret or start a drag selection from wherever the pointer
// landed, so a little pointer movement left only part of the text selected.
address.addEventListener('mousedown', event => {
  if (document.activeElement === address || event.button !== 0) return;
  event.preventDefault();
  address.focus();
  address.select();
});
address.addEventListener('blur', () => render());
// Keep focus in the field so the typed text survives the click.
el('go').addEventListener('mousedown', event => event.preventDefault());
el('navigate').addEventListener('submit', async event => {
  event.preventDefault();
  const input = address.value.trim();
  if (!input) return;
  const direct = /^https?:\/\//i.test(input);
  const hostname = /^(?:localhost|[^\s/]+\.[^\s/]+|\[[0-9a-f:]+\])(?::\d+)?(?:\/|$)/i.test(input);
  const url = direct ? input : hostname ? 'https://' + input : 'https://www.google.com/search?q=' + encodeURIComponent(input);
  let id = active;
  if (!id) id = (await perform('new'))?.id;
  if (id) {
    canvas.focus();
    await perform('navigate', id, url);
  }
});
el('connect').onclick = connect;
el('reconnect').onclick = connect;
el('new').onclick = async () => { if (await perform('new')) { address.value = ''; address.focus(); } };
el('back').onclick = () => perform('back');
el('forward').onclick = () => perform('forward');
el('reload').onclick = () => screen.loading
  ? screen.call('Page.stopLoading').catch(() => {})
  : perform('reload');
el('fullscreen').onclick = async () => {
  try {
    if (document.fullscreenElement) await document.exitFullscreen();
    else await root.requestFullscreen();
  } catch { message.textContent = 'Full screen is unavailable.'; }
};

function showPanel(id) {
  el('panel').hidden = !id;
  for (const section of ['find-form', 'history-list']) el(section).hidden = section !== id;
}
el('dismiss').onclick = () => showPanel();
el('find').onclick = () => {
  showPanel('find-form');
  el('query').focus();
};
el('find-form').onsubmit = async event => {
  event.preventDefault();
  const found = await perform('find', active, el('query').value);
  if (found && !found.result?.value) message.textContent = 'No match on this page.';
};
el('history').onclick = async () => {
  const result = await perform('history');
  if (!result) return;
  const list = el('history-list');
  list.replaceChildren();
  const title = document.createElement('strong');
  title.textContent = 'Tab history';
  list.append(title);
  for (const entry of [...result.entries].reverse()) {
    const item = document.createElement('p');
    item.textContent = entry.title || entry.url;
    item.title = entry.url;
    list.append(item);
  }
  showPanel('history-list');
};
el('capture').onclick = async () => {
  const result = await perform('screenshot');
  if (!result?.data) return;
  const href = URL.createObjectURL(new Blob([Uint8Array.from(atob(result.data), char => char.charCodeAt(0))], { type: 'image/png' }));
  const download = document.createElement('a');
  download.href = href;
  download.download = 'browser.png';
  download.click();
  setTimeout(() => URL.revokeObjectURL(href), 1000);
};
el('menu').querySelectorAll('button').forEach(button => {
  button.addEventListener('click', () => { el('menu').open = false; });
});

const portList = el('port-list');
async function loadPorts() {
  portList.replaceChildren(Object.assign(document.createElement('p'), { textContent: 'Looking for web servers…' }));
  try {
    const found = await api('ports');
    const current = pages.find(page => page.id === active)?.url ?? '';
    const items = found.map(({ port, name }) => {
      const item = document.createElement('button');
      item.role = 'menuitemradio';
      item.textContent = `${name} · :${port}`;
      item.setAttribute('aria-checked', /^https?:\/\/(localhost|127\.0\.0\.1):/.test(current) && new URL(current).port === String(port));
      item.onclick = async () => {
        el('ports').open = false;
        // A tab that already has a page keeps it; only an empty tab is reused.
        const url = pages.find(page => page.id === active)?.url;
        const id = active && (!url || url === 'about:blank') ? active : (await perform('new'))?.id;
        if (id) await perform('navigate', id, `http://localhost:${port}/`);
      };
      return item;
    });
    portList.replaceChildren(...(items.length ? items : [Object.assign(document.createElement('p'), { textContent: 'No web servers found.' })]));
  } catch {
    portList.replaceChildren(Object.assign(document.createElement('p'), { textContent: 'Could not list ports.' }));
  }
}
el('ports').addEventListener('toggle', () => { if (el('ports').open) { el('menu').open = false; void loadPorts(); } });
el('menu').addEventListener('toggle', () => { if (el('menu').open) el('ports').open = false; });

root.addEventListener('keydown', event => {
  if (event.altKey && !event.ctrlKey && !event.metaKey && connected) {
    if (event.code === 'KeyL') { event.preventDefault(); address.focus(); address.select(); }
    if (event.code === 'KeyT') { event.preventDefault(); el('new').click(); }
  }
  if (event.key === 'Escape') { el('menu').open = false; el('ports').open = false; showPanel(); }
});
render();
connect();

return () => {
  connected = false;
  link.close();
  clearTimeout(frontmostTimer);
  clearTimeout(resizeTimer);
  sizeObserver.disconnect();
  document.removeEventListener('visibilitychange', onVisibility);
  screen.detach();
  input.dispose();
  host.replaceChildren();
};
}
