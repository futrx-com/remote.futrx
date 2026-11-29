// The Browser drawer's viewer. It runs inside Remote's page, so every id and
// style is prefixed, nothing listens on the document, and it stops streaming
// while its pane is closed. All traffic goes through `api` (JSON calls) and
// `openPipe` (a live DevTools session), which the extension supplies.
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

export function mountBrowserView(host, { api, openPipe, setStatus }) {
host.innerHTML = TEMPLATE;
const root = host.querySelector('.rb');
const el = id => root.querySelector('#rb-' + id);
const address = el('address');
const message = el('message');
const canvas = el('screen');
const stage = el('stage');
const mac = /Mac|iPhone|iPad/.test(navigator.platform);
let disposed = false;
// False while the pane is closed or the tab is hidden: nothing streams then.
let visible = true;
let active;
let connected = false;
let pages = [];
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

// One DevTools session on the active tab. Chromium paints the page into
// screencast frames sized to this pane, so its own window chrome and
// infobars never reach the view. Overrides end with the session.
// Frames follow Chromium's real device scale, which the launcher sets to 2x;
// maxWidth/maxHeight scale them down for 1x displays.
// While the page moves under the pointer, frames are smaller and lower quality
// so more of them fit through each round trip; a sharp frame follows once the
// input has stopped.
const CAST = { sharp: { quality: 80 }, fast: { quality: 45 } };
const SETTLE_MS = 350;

const screen = {
  mode: 'sharp',
  pixelRatio: 1,
  id: undefined,
  pipe: undefined,
  opening: false,
  generation: 0,
  seq: 0,
  pending: new Map(),
  loading: false,

  attach(id) {
    if (id === this.id && (this.pipe || this.opening)) return;
    this.detach();
    this.id = id;
    if (!id || !visible) return;
    const generation = ++this.generation;
    this.opening = true;
    const current = () => generation === this.generation;
    openPipe(id, {
      onEvent: event => { if (current()) this.receive(event); },
      onFrame: bytes => { if (current()) draw(bytes); },
      onClose: () => {
        if (!current()) return;
        this.pipe = undefined;
        this.id = undefined;
        setLoading(false);
      },
    }).then(pipe => {
      if (!current()) return pipe.close();
      this.opening = false;
      message.textContent = '';
      this.mode = 'sharp';
      this.pipe = pipe;
      void this.call('Page.enable');
      void agentCursor.watch(this);
      void this.call('Inspector.enable');
      void this.call('Emulation.setFocusEmulationEnabled', { enabled: true });
      void this.start();
      void this.syncHistory();
    }).catch((error) => {
      if (!current()) return;
      this.opening = false;
      this.id = undefined;
      // Say why the page area stays empty instead of leaving it blank.
      message.textContent = error?.message || 'The live view could not start.';
    });
  },

  detach() {
    const pipe = this.pipe;
    this.generation++;
    this.pipe = undefined;
    this.opening = false;
    this.id = undefined;
    for (const { reject } of this.pending.values()) reject(new Error('Tab closed.'));
    this.pending.clear();
    agentCursor.hide();
    pipe?.close();
  },

  call(method, params = {}) {
    if (!this.pipe) return Promise.reject(new Error('Not connected.'));
    const id = ++this.seq;
    const reply = new Promise((resolve, reject) => this.pending.set(id, { resolve, reject }));
    this.pipe.send({ id, method, params });
    return reply;
  },

  async start() {
    const { width, height } = stage.getBoundingClientRect();
    if (width < 1 || height < 1) return;
    const scale = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(width * scale);
    canvas.height = Math.round(height * scale);
    try {
      await this.call('Emulation.setDeviceMetricsOverride', {
        width: Math.round(width), height: Math.round(height), deviceScaleFactor: scale, mobile: false,
      });
      this.pixelRatio = scale;
      await this.restartCast();
    } catch { /* The session closed while resizing. */ }
  },

  // (Re)starts the screencast in the current mode. Moving frames drop to one
  // CSS pixel per pixel (or three quarters on a 1x display) as well as lower
  // quality; the canvas scales them back up.
  async restartCast() {
    const shrink = this.mode === 'fast' ? (this.pixelRatio > 1 ? 1 / this.pixelRatio : 0.75) : 1;
    await this.call('Page.stopScreencast');
    await this.call('Page.startScreencast', {
      format: 'jpeg',
      quality: CAST[this.mode].quality,
      maxWidth: Math.round(canvas.width * shrink),
      maxHeight: Math.round(canvas.height * shrink),
    });
  },

  setMode(mode) {
    if (mode === this.mode) return;
    this.mode = mode;
    if (this.pipe) void this.restartCast().catch(() => {});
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
      if (!this.loading) void refresh().catch(() => {});
    } else if (method === 'Page.frameNavigated' && !params.frame.parentId) {
      const page = pages.find(item => item.id === this.id);
      if (page) page.url = params.frame.url;
      render();
      void this.syncHistory();
    } else if (method === 'Runtime.bindingCalled' && params.name === agentCursor.binding) {
      agentCursor.move(params.payload);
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

// The page reports every pointer event it receives, whether it came from an
// agent driving Chromium or from this view. Events that follow the viewer's
// own input are ignored; the rest move a cursor drawn over the canvas.
let localInputAt = 0;
for (const type of ['pointerdown', 'pointermove', 'wheel', 'keydown']) {
  canvas.addEventListener(type, () => { localInputAt = performance.now(); }, true);
}
const agentCursor = {
  binding: '__browserCursor',
  element: el('agent-cursor'),
  timer: undefined,
  script: `(() => {
    if (window !== window.top || window.__browserCursorOn) return;
    window.__browserCursorOn = true;
    let last = 0;
    const send = (type, event) => {
      if (typeof window.__browserCursor !== 'function') return;
      const now = performance.now();
      if (type === 'move' && now - last < 30) return;
      last = now;
      window.__browserCursor(type + ',' + Math.round(event.clientX) + ',' + Math.round(event.clientY));
    };
    addEventListener('mousemove', event => send('move', event), true);
    addEventListener('mousedown', event => send('down', event), true);
  })()`,

  async watch(session) {
    try {
      await session.call('Runtime.enable');
      await session.call('Runtime.addBinding', { name: this.binding });
      await session.call('Page.addScriptToEvaluateOnNewDocument', { source: this.script });
      await session.call('Runtime.evaluate', { expression: this.script });
    } catch { /* The session closed. */ }
  },

  move(payload) {
    if (performance.now() - localInputAt < 600) return;
    const [type, x, y] = String(payload).split(',');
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
  nextFrame = data;
  if (decoding) return;
  decoding = true;
  while (nextFrame) {
    const frame = nextFrame;
    nextFrame = undefined;
    try {
      const image = await createImageBitmap(new Blob([frame], { type: 'image/jpeg' }));
      canvas.getContext('2d').drawImage(image, 0, 0, canvas.width, canvas.height);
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

// Scrolling, dragging and paging keys put the stream in its fast mode until
// the input has been quiet for a moment.
let settleTimer;
function motion() {
  screen.setMode('fast');
  clearTimeout(settleTimer);
  settleTimer = setTimeout(() => screen.setMode('sharp'), SETTLE_MS);
}
const scrollKeys = new Set(['PageUp', 'PageDown', 'ArrowUp', 'ArrowDown', 'Home', 'End', ' ']);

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
const buttonNames = ['left', 'middle', 'right'];
function mouse(type, event) {
  void screen.call('Input.dispatchMouseEvent', {
    type, ...point(event),
    button: type === 'mouseMoved' ? (event.buttons & 1 ? 'left' : 'none') : buttonNames[event.button] ?? 'none',
    buttons: event.buttons,
    clickCount: type === 'mouseMoved' ? 0 : Math.max(event.detail, 1),
  }).catch(() => {});
}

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

// Touch: a drag scrolls the page and a tap clicks. Without this the browser
// claims the gesture for its own scrolling and cancels the pointer.
const touch = { id: undefined, x: 0, y: 0, startX: 0, startY: 0, moved: false, velocity: 0, at: 0, glide: 0 };
function wheel(event, deltaY, deltaX = 0) {
  motion();
  void screen.call('Input.dispatchMouseEvent', {
    type: 'mouseWheel', ...point(event), deltaX, deltaY,
  }).catch(() => {});
}
function touchDown(event) {
  cancelAnimationFrame(touch.glide);
  canvas.setPointerCapture(event.pointerId);
  Object.assign(touch, { id: event.pointerId, x: event.clientX, y: event.clientY, startX: event.clientX, startY: event.clientY, moved: false, velocity: 0, at: performance.now() });
}
function touchMove(event) {
  if (event.pointerId !== touch.id) return;
  const dx = touch.x - event.clientX;
  const dy = touch.y - event.clientY;
  if (!touch.moved && Math.hypot(event.clientX - touch.startX, event.clientY - touch.startY) < 8) return;
  touch.moved = true;
  const now = performance.now();
  touch.velocity = dy / Math.max(now - touch.at, 1);
  touch.at = now;
  touch.x = event.clientX;
  touch.y = event.clientY;
  wheel(event, dy, dx);
}
function touchUp(event) {
  if (event.pointerId !== touch.id) return;
  touch.id = undefined;
  if (!touch.moved) {
    canvas.focus();
    const tap = { clientX: event.clientX, clientY: event.clientY, button: 0, detail: 1 };
    mouse('mouseMoved', { ...tap, buttons: 0 });
    mouse('mousePressed', { ...tap, buttons: 1 });
    mouse('mouseReleased', { ...tap, buttons: 0 });
    return;
  }
  // Let the page coast after a flick.
  let velocity = performance.now() - touch.at < 80 ? touch.velocity : 0;
  let last = performance.now();
  const coast = time => {
    velocity *= Math.pow(0.995, time - last);
    if (Math.abs(velocity) < 0.03) return;
    wheel(event, velocity * (time - last));
    last = time;
    touch.glide = requestAnimationFrame(coast);
  };
  touch.glide = requestAnimationFrame(coast);
}
canvas.addEventListener('pointercancel', event => { if (event.pointerId === touch.id) touch.id = undefined; });

canvas.addEventListener('pointerdown', event => {
  if (event.pointerType === 'touch') return touchDown(event);
  if (event.button === 2) return;
  canvas.focus();
  canvas.setPointerCapture(event.pointerId);
  flushMove();
  mouse('mousePressed', event);
});
canvas.addEventListener('pointerup', event => {
  if (event.pointerType === 'touch') return touchUp(event);
  if (event.button === 2) return;
  if (event.button === 1 || event.button === 0 && (mac ? event.metaKey : event.ctrlKey)) {
    linkOpenedAt = Date.now();
    for (const delay of [250, 700, 1500]) setTimeout(() => void refresh().catch(() => {}), delay);
  }
  flushMove();
  mouse('mouseReleased', event);
});
// Moves are coalesced to one per display frame so a click never waits
// behind a backlog of them.
let pendingMove;
function flushMove() {
  if (!pendingMove) return;
  const event = pendingMove;
  pendingMove = undefined;
  mouse('mouseMoved', event);
  if (!event.buttons) void updateCursor(event);
}
canvas.addEventListener('pointermove', event => {
  if (event.pointerType === 'touch') return touchMove(event);
  if (!pendingMove) requestAnimationFrame(flushMove);
  pendingMove = event;
});
// Chromium's native context menu would open in the hidden window.
canvas.addEventListener('contextmenu', event => event.preventDefault());
canvas.addEventListener('wheel', event => {
  event.preventDefault();
  motion();
  const unit = event.deltaMode === 1 ? 40 : event.deltaMode === 2 ? canvas.clientHeight : 1;
  void screen.call('Input.dispatchMouseEvent', {
    type: 'mouseWheel', ...point(event), deltaX: event.deltaX * unit, deltaY: event.deltaY * unit,
  }).catch(() => {});
}, { passive: false });

const textKeys = { Enter: '\r', Tab: '\t' };
function key(type, event) {
  if (type === 'keyDown' && scrollKeys.has(event.key)) motion();
  const command = event.ctrlKey || event.metaKey;
  const text = !command && (event.key.length === 1 ? event.key : textKeys[event.key]);
  void screen.call('Input.dispatchKeyEvent', {
    type: type === 'keyDown' && !text ? 'rawKeyDown' : type,
    modifiers: modifiers(event),
    key: event.key,
    code: event.code,
    windowsVirtualKeyCode: event.keyCode,
    ...(type === 'keyDown' && text && { text, unmodifiedText: text }),
    autoRepeat: event.repeat,
  }).catch(() => {});
}
canvas.addEventListener('keydown', event => {
  const command = mac ? event.metaKey : event.ctrlKey;
  if (command && event.code === 'KeyL') { event.preventDefault(); address.focus(); address.select(); return; }
  if (command && event.code === 'KeyR') { event.preventDefault(); el('reload').click(); return; }
  if (command && event.code === 'BracketLeft') { event.preventDefault(); el('back').click(); return; }
  if (command && event.code === 'BracketRight') { event.preventDefault(); el('forward').click(); return; }
  // Paste arrives through the paste event with the user's clipboard.
  if (command && event.code === 'KeyV') return;
  if (event.isComposing) return;
  event.preventDefault();
  key('keyDown', event);
});
canvas.addEventListener('keyup', event => {
  if (event.isComposing) return;
  event.preventDefault();
  key('keyUp', event);
});
canvas.addEventListener('paste', event => {
  event.preventDefault();
  const text = event.clipboardData?.getData('text/plain');
  if (text) void screen.call('Input.insertText', { text }).catch(() => {});
});
canvas.addEventListener('compositionend', event => {
  if (event.data) void screen.call('Input.insertText', { text: event.data }).catch(() => {});
});
// Copy and cut read the page selection into the user's clipboard.
canvas.addEventListener('keydown', async event => {
  if (!(mac ? event.metaKey : event.ctrlKey) || !['KeyC', 'KeyX'].includes(event.code)) return;
  try {
    const { result } = await screen.call('Runtime.evaluate', {
      expression: `(() => { const node = document.activeElement; if (node && 'selectionStart' in node && node.value) return node.value.slice(node.selectionStart, node.selectionEnd); return String(getSelection()); })()`,
      returnByValue: true,
    });
    if (result.value) await navigator.clipboard.writeText(result.value);
  } catch { message.textContent = 'Copy is unavailable in this view.'; }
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

function render() {
  const selected = pages.find(page => page.id === active);
  const list = el('tabs');
  const focused = document.activeElement?.dataset.tabKey;
  const offset = list.scrollLeft;
  list.replaceChildren(...pages.map(page => {
    const row = document.createElement('div');
    row.className = page.id === active ? 'tab active' : 'tab';
    const tab = document.createElement('button');
    tab.type = 'button';
    tab.role = 'tab';
    tab.className = 'title';
    tab.dataset.tabKey = page.id;
    tab.ariaSelected = String(page.id === active);
    tab.textContent = page.url === 'about:blank' ? 'New tab' : page.title || hostOf(page.url);
    tab.title = tab.textContent;
    tab.onclick = () => perform('activate', page.id);
    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'icon close';
    close.dataset.tabKey = 'close-' + page.id;
    close.ariaLabel = 'Close ' + tab.textContent;
    close.innerHTML = '<svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6 6 18"/></svg>';
    close.onclick = () => perform('close', page.id);
    row.append(tabIcon(page), tab, close);
    return row;
  }));
  list.scrollLeft = offset;
  if (focused) [...list.querySelectorAll('button')].find(item => item.dataset.tabKey === focused)?.focus();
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
  if (disposed || !connected || version !== refreshVersion) return;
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
    setTimeout(() => void refresh().catch(() => {}), 600);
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

async function connect() {
  connected = false;
  screen.detach();
  el('connect').hidden = true;
  el('welcome').hidden = false;
  el('welcome-text').textContent = 'Connecting to the browser…';
  try {
    await api('action', { action: 'start' });
    if (disposed) return;
    connected = true;
    setStatus?.({ label: 'Connected', active: true });
    el('welcome').hidden = true;
    message.textContent = '';
    await refresh();
    render();
    if (!pages.length) await perform('new');
  } catch (error) {
    connected = false;
    setStatus?.({ label: 'Not connected', active: false });
    el('welcome-text').textContent = error.message;
    el('connect').hidden = false;
    render();
  }
}

async function perform(action, id = active, value) {
  try {
    const result = await api('action', { action, id, value });
    message.textContent = '';
    // A tab the user asked for is theirs to see at once.
    if (result.id) known.add(result.id);
    await refresh();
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
void connect();
const refreshTimer = setInterval(() => {
  if (connected && visible) void refresh().catch(error => { message.textContent = error.message; });
}, 1200);

return () => {
  disposed = true;
  clearInterval(refreshTimer);
  clearTimeout(resizeTimer);
  clearTimeout(settleTimer);
  sizeObserver.disconnect();
  document.removeEventListener('visibilitychange', onVisibility);
  screen.detach();
  host.replaceChildren();
};
}
