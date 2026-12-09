import RFB from './qa-rfb.js';
import { socketUrl } from './link.js';
import { createLinkFactory } from './transport.js';
import { createTabStrip } from './tab-strip.js';

export function mountDesktop(body, context, backend) {
  const root = document.createElement('div');
  root.className = 'rb';
  root.innerHTML = `<header><div class="strip">
    <div id="rb-tabs" role="tablist" aria-label="Browser tabs"></div>
    <button class="icon" type="button" aria-label="New tab" title="New tab" disabled>
      <svg viewBox="0 0 24 24"><path d="M12 5v14M5 12h14"/></svg>
    </button>
  </div></header><main></main><footer role="status"></footer>`;
  body.append(root);
  const screen = root.querySelector('main');
  const message = root.querySelector('footer');
  const newTab = root.querySelector('button');
  const target = { projectId: context.projectId };
  let order = [];
  let disposed = false;
  let desktop;

  async function act(action, id) {
    try {
      message.textContent = '';
      await link.rpc('action', { action, id });
      desktop?.focus();
    } catch (error) {
      message.textContent = error.message;
    }
  }

  const renderTabs = createTabStrip(root.querySelector('[role=tablist]'),
    id => act('showDesktopTab', id), id => act('close', id));
  const openLink = createLinkFactory(backend, context.projectId, context.browserDeviceId, () => {});
  const link = openLink({
    onOpen: () => act('start'),
    onState(state) {
      if (state !== 'open') {
        newTab.disabled = true;
        renderTabs([], undefined);
      }
    },
    onTabs(pages, down) {
      newTab.disabled = down;
      // Chromium lists the most recently active target first. Keep display
      // order stable as selection moves between tabs on the shared desktop.
      const byId = new Map(pages.map(page => [page.id, page]));
      order = order.filter(id => byId.has(id));
      for (const { id } of [...pages].reverse()) if (!order.includes(id)) order.push(id);
      renderTabs(order.map(id => byId.get(id)), pages[0]?.id);
    },
  });
  newTab.onclick = () => act('new');
  context.setStatus({ label: 'Connecting noVNC', active: false });
  async function connect() {
    const { ticket } = await backend.call('ticket', { ...target, query: { device: context.browserDeviceId } });
    if (disposed) return;
    const url = new URL(socketUrl(backend.url('ticket', target), window.location.origin));
    url.pathname += '/desktop';
    url.searchParams.set('ticket', ticket);
    desktop = new RFB(screen, url.href, { shared: true });
    desktop.scaleViewport = true;
    desktop.addEventListener('connect', () => context.setStatus({ label: 'noVNC', active: true }));
    desktop.addEventListener('disconnect', () => {
      if (!disposed) context.setStatus({ label: 'Disconnected · reopen drawer', active: false });
    });
  }
  connect().catch(() => {
    if (!disposed) context.setStatus({ label: 'Could not open noVNC', active: false });
  });
  return () => { disposed = true; link.close(); desktop?.disconnect(); root.remove(); };
}
