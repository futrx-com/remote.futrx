import { mountBrowserView } from "./view.js";
import { createTransport } from "./transport.js";

const GLOBE = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true">' +
  '<circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18"/></svg>';

export default function activate(remote) {
  if (!remote.ui.registerDrawer) return;
  return remote.ui.registerDrawer({
    id: "browser",
    title: "Browser",
    label: "Browser",
    icon: GLOBE,
    defaultWidth: 560,
    minWidth: 320,
    when: (target) => Boolean(target.projectId) && remote.backend.available,
    mount(body, context) {
      const { api, openPipe } = createTransport(remote.backend, context.projectId);
      context.setStatus({ label: "Connecting", active: false });
      return mountBrowserView(body, { api, openPipe, setStatus: context.setStatus });
    },
  });
}
