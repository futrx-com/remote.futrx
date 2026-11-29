const globe = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18"/></svg>';

function drawerUrl(context, label) {
  if (!context.projectId || !label) return null;
  const workspace = /^\/var\/lib\/remote\/projects\/([a-z0-9][a-z0-9-]*)\/workspace(?:\/|$)/.exec(context.cwd ?? "");
  if (!workspace) return null;
  const url = new URL(window.location.origin);
  url.hostname = `${label}--${workspace[1]}.${url.hostname}`;
  return url.href;
}

export default function activate(remote) {
  if (!remote.ui.registerDrawer) return;
  const urlFor = (context) => drawerUrl(context, remote.application.web?.subdomain);
  return remote.ui.registerDrawer({
    id: "browser",
    title: "Browser",
    label: "Browser drawer",
    icon: globe,
    defaultWidth: 560,
    minWidth: 320,
    when: (context) => Boolean(urlFor(context)),
    mount(body, context) {
      const url = urlFor(context);
      if (!url) return;
      const frame = document.createElement("iframe");
      frame.title = "Browser";
      frame.src = url;
      frame.allowFullscreen = true;
      frame.allow = "clipboard-read; clipboard-write; fullscreen";
      frame.style.cssText = "display:block;width:100%;height:100%;border:0";
      body.append(frame);
      return () => frame.remove();
    },
  });
}
