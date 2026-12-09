import { mountDesktop } from './qa-vnc.js';
import { mountBrowserView } from "./view.js";
import { createLinkFactory } from "./transport.js";

const COPY = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/></svg>';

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
      if (context.projectId === 'fac748ef4ba2') return mountDesktop(body, context, remote.backend);
      const openLink = createLinkFactory(remote.backend, context.projectId, context.browserDeviceId, (id) => {
        context.setActions([{
          id: "copy-context",
          label: "Copy Browser viewer ID for agent",
          icon: COPY,
          onClick: () => void navigator.clipboard.writeText(id),
        }]);
      });
      context.setStatus({ label: "Connecting", active: false });
      return mountBrowserView(body, {
        openLink,
        setStatus: context.setStatus,
        projectPreviewUrl: context.projectPreviewUrl,
      });
    },
  });
}
