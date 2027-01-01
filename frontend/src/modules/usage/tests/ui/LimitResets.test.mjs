import assert from "node:assert/strict";
import { afterAll, test } from "vitest";
import { createServer } from "vite";
import { createElement as h } from "react";
import { renderToString } from "react-dom/server";

const server = await createServer({
  server: { middlewareMode: true, ws: false },
  logLevel: "error",
});
afterAll(() => server.close());
const { AuthContext } = await server.ssrLoadModule(
  "/src/modules/auth/state/AuthContext.ts",
);
const { ConfirmContext } = await server.ssrLoadModule(
  "/src/core/state/memory/ConfirmContext.ts",
);
const { limitResetStore } = await server.ssrLoadModule(
  "/src/modules/usage/state/limitResetStore.ts",
);
const { PlanQuotaSection } = await server.ssrLoadModule(
  "/src/modules/usage/ui/web/PlanQuotaSection.tsx",
);
const { LimitResetNotice } = await server.ssrLoadModule(
  "/src/modules/usage/ui/web/LimitResetNotice.tsx",
);

const entry = {
  provider: "codex",
  label: "Codex",
  authentication: { mode: "managed-device" },
  status: {
    login: { active: false },
    authenticated: true,
    managedAuthenticated: true,
    managedAccounts: {
      activeAccountId: "work",
      items: [
        { id: "work", label: "Work", active: true },
        { id: "spare", label: "Spare", active: false },
        { id: "silent", label: "Silent", active: false },
      ],
    },
  },
};
// Server rendering reads a store's initial state.
Object.assign(limitResetStore.getInitialState(), {
  accounts: [
    { provider: "codex", accountId: "work", available: 2 },
    { provider: "codex", accountId: "spare", available: 0 },
    { provider: "codex", available: 7 },
  ],
});

function render(component, isAdmin = true, providers = [entry]) {
  const value = {
    auth: { authenticated: true, isAdmin },
    agentAuth: { providers, starting: {}, actionErrors: {} },
  };
  return renderToString(
    h(
      AuthContext.Provider,
      { value },
      h(ConfirmContext.Provider, { value: () => {} }, h(component, {})),
    ),
  );
}

test("plan limits offer a reset only on accounts that have one", () => {
  const html = render(PlanQuotaSection);
  assert.match(html, /2 limit resets available/);
  assert.match(html, /No limit resets available/);
  assert.equal(html.match(/Use reset/g).length, 1);
  assert.match(html, /Use a limit reset on Codex · Work/);
  // The current login is not what chats use while a saved account is active.
  assert.doesNotMatch(html, /7 limit resets/);
});

test("a provider whose resets are used elsewhere links there per account", () => {
  const claude = (accounts, authenticated = true) =>
    render(PlanQuotaSection, true, [
      {
        ...entry,
        provider: "claude",
        label: "Claude",
        limitResetGuide: {
          note: "Used on the vendor's site.",
          url: "https://vendor.example/usage",
          label: "Check for resets",
        },
        status: {
          login: { active: false },
          authenticated,
          managedAuthenticated: authenticated,
          managedAccounts: accounts,
        },
      },
    ]);
  const links = (html) =>
    html.match(/href="https:\/\/vendor\.example\/usage"/g)?.length ?? 0;
  const saved = entry.status.managedAccounts;
  assert.equal(links(claude(saved)), 3);
  assert.doesNotMatch(claude(saved), /Use reset/);
  // The current login gets one too, but only when there is a login.
  assert.equal(links(claude({ items: [] })), 1);
  assert.equal(links(claude({ items: [] }, false)), 0);
});

test("only administrators are told about resets", () => {
  const html = render(LimitResetNotice);
  assert.match(html, /Codex · Work/);
  assert.match(html, /Dismiss/);
  assert.doesNotMatch(html, /Spare/);
  assert.equal(render(LimitResetNotice, false), "");
});
