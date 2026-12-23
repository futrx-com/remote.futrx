import assert from "node:assert/strict";
import { test } from "vitest";
import type { ComposerProviderOption } from "@/modules/harnesses/models/harnessCapabilities.ts";
import { modelPickerService as service } from "@/modules/chat/services/modelPickerService.ts";

const model = (value: string) => ({
  value,
  label: value.toUpperCase(),
  sub: "",
});
const providers: ComposerProviderOption[] = [
  { value: "codex", label: "Codex", models: [model("sol"), model("astra")] },
  { value: "claude", label: "Claude", models: [model("opus")] },
  { value: "kimi", label: "Kimi", disabled: true, models: [model("k2")] },
];
const entries = service.entries(providers, {
  provider: "codex",
  model: "sol",
  options: [model("sol"), model("luna")],
});
const names = (rows: typeof entries) => rows.map((row) => row.value);

test("uses the live list for the chat's agent and the catalog for the rest", () => {
  assert.deepEqual(names(entries), ["sol", "luna", "opus", "k2"]);
});

test("keeps a model the agent no longer reports", () => {
  const rows = service.entries(providers, {
    provider: "codex",
    model: "retired",
    options: [model("sol")],
  });
  assert.deepEqual([rows[0].value, rows[0].custom], ["retired", true]);
});

test("shows one agent, or the starred models across agents", () => {
  assert.deepEqual(
    names(
      service.visible(
        entries,
        { kind: "provider", provider: "claude" },
        "",
        new Set(),
      ),
    ),
    ["opus"],
  );
  const starred = new Set([
    service.key("claude", "opus"),
    service.key("codex", "luna"),
  ]);
  assert.deepEqual(
    names(service.visible(entries, { kind: "favorites" }, "", starred)),
    ["luna", "opus"],
  );
});

test("searches every usable agent and never offers an unavailable one", () => {
  const view = { kind: "provider", provider: "codex" } as const;
  assert.deepEqual(
    names(service.visible(entries, view, "claude op", new Set())),
    ["opus"],
  );
  assert.deepEqual(names(service.visible(entries, view, "k2", new Set())), []);
  assert.deepEqual(
    names(
      service.visible(
        entries,
        { kind: "provider", provider: "kimi" },
        "",
        new Set(),
      ),
    ),
    [],
  );
});

test("toggles favourites without changing the previous set", () => {
  const before = new Set<string>();
  const added = service.toggleFavorite(before, "a");
  assert.deepEqual(
    [[...before], [...added], [...service.toggleFavorite(added, "a")]],
    [[], ["a"], []],
  );
});

test("arrow keys wrap and cope with an empty list", () => {
  assert.deepEqual(
    [service.step(0, -1, 3), service.step(2, 1, 3), service.step(0, 1, 0)],
    [2, 0, 0],
  );
});

test("switching accounts filters vendor models, favorites and custom entries", () => {
  const models = [model(""), model("one/a"), model("two/b")];
  const all = service.entries([{ value: "pi", label: "Pi", models }], {
    provider: "pi",
    model: "one/old",
    options: models,
  });
  const scoped = service.forAccounts(all, () => "two");
  assert.deepEqual(names(scoped), ["", "two/b"]);
  assert.deepEqual(names(service.forAccounts(all, () => "one")), [
    "one/old",
    "",
    "one/a",
  ]);
  assert.deepEqual(
    service.visible(scoped, { kind: "favorites" }, "", new Set([all[0].key])),
    [],
  );
  assert.deepEqual(
    service.forAccounts(entries, () => undefined),
    entries,
  );
});
