import assert from "node:assert/strict";
import { afterAll, test } from "vitest";
import { createServer } from "vite";

// Use the app's JSX and SVG loaders to exercise both harness selectors.
const server = await createServer({
  server: { middlewareMode: true, hmr: false },
  logLevel: "error",
  ssr: { noExternal: ["preact", "preact-render-to-string", "zustand"] },
});
afterAll(() => server.close());
const { h } = await server.ssrLoadModule("preact");
const { renderToString } = await server.ssrLoadModule(
  "preact-render-to-string",
);
const { AuthContext } = await server.ssrLoadModule(
  "/src/modules/auth/state/memory/AuthContext.ts",
);
const { ConfirmContext } = await server.ssrLoadModule(
  "/src/core/state/memory/ConfirmContext.ts",
);
const { HarnessAuthSettingsList } = await server.ssrLoadModule(
  "/src/modules/harnesses/ui/HarnessAuthSettings.tsx",
);

function settings(managedAccounts) {
  const entry = {
    provider: "claude",
    label: "Claude",
    authentication: { mode: "managed-code" },
    status: {
      login: { active: false },
      authenticated: false,
      accounts: { items: [], defaultAllowed: false },
      managedAuthenticated: true,
      managedAccounts: { items: managedAccounts },
    },
  };
  const agentAuth = { providers: [entry], starting: {}, actionErrors: {} };
  return renderToString(
    h(
      AuthContext.Provider,
      { value: { agentAuth } },
      h(
        ConfirmContext.Provider,
        { value: () => {} },
        h(HarnessAuthSettingsList, {}),
      ),
    ),
  );
}

test("an importable host login stays in Built-in until an account is saved", () => {
  const html = settings([]);
  assert.match(html, /Save current login/);
  assert.match(html, /No saved harness accounts/);
  assert.doesNotMatch(html, /value="claude"/);
});

test("run settings show the harness once per selector independently of the administrator's assignments", () => {
  const html = settings([
    { id: "a", label: "First login", active: true },
    { id: "b", label: "Second login", active: false },
  ]);
  const panel = html.split('id="harness-panel-run-settings"')[1];
  assert.ok(panel);
  assert.equal(panel.match(/<option /g)?.length, 1);
  assert.match(panel, /<option [^>]*value="claude"[^>]*>Claude<\/option>/);
  assert.equal(panel.match(/aria-pressed=/g)?.length, 1);
  assert.doesNotMatch(panel, /First login|Second login|\d+ accounts?/);
});
