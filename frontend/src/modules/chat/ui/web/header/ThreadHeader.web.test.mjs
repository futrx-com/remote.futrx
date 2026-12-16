import assert from "node:assert/strict";
import { afterAll, test } from "vitest";
import { createServer } from "vite";

// Load the actual TSX and its imports without a browser or a second JSX setup.
const server = await createServer({
  server: { middlewareMode: true, hmr: false },
  logLevel: "error",
  ssr: { noExternal: ["zustand", "preact", "preact-render-to-string"] },
});
afterAll(() => server.close());
const { ThreadHeader } = await server.ssrLoadModule(
  "/src/modules/chat/ui/web/header/ThreadHeader.web.tsx",
);

const { h } = await server.ssrLoadModule("preact");
const { WorkspaceActions } = await server.ssrLoadModule(
  "/src/modules/chat/ui/web/header/WorkspaceActions.web.tsx",
);
const { renderToString } = await server.ssrLoadModule(
  "preact-render-to-string",
);

test("chat header exposes shortcuts and keeps search accessible without a keyboard", () => {
  const html = renderToString(
    ThreadHeader({
      chat: { title: "Test chat" },
      actions: h(WorkspaceActions, {
        find: { open: false },
        cwd: "~",
        orientation: "horizontal",
        extensionDrawers: [{ id: "files", label: "Files", icon: "" }],
      }),
      find: { open: false },
      onHamburger() {},
    }),
  );
  assert.match(
    html,
    /aria-label="Keyboard shortcuts"[^>]*aria-haspopup="dialog"/,
  );
  assert.match(html, /aria-label="Find in chat"[^>]*md:hidden/);
  assert.match(
    html,
    /aria-label="Keyboard shortcuts"[^>]*class="hidden [^"]*md:grid/,
  );
  assert.match(html, /<dialog[^>]*aria-label="Keyboard shortcuts"/);
  for (const action of ["Find in chat", "Search chats and projects"]) {
    assert.match(html, new RegExp("<button[^>]*><span>" + action));
  }
  assert.match(
    html,
    /aria-label="Files".*?bg-line-strong.*?aria-label="Keyboard shortcuts".*?aria-label="Open a surface"/s,
  );
  assert.match(html, /Shift Enter/);
  assert.match(html, /Choose model by position/);
});
