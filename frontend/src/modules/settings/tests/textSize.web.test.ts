import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import postcss from "postcss";
import { test } from "vitest";
import { STORAGE_KEYS } from "@/core/constants/storageKeys.ts";
import { TEXT_SCALES } from "@/modules/settings/constants/settings.ts";
import { textSizeState } from "@/modules/settings/state/textSizeState.web.ts";

const frontend = join(import.meta.dirname, "../../../..");

function mountBrowser(stored?: string) {
  const store = new Map<string, string>();
  if (stored) store.set(STORAGE_KEYS.textSize, stored);
  const applied = new Map<string, string>();
  (globalThis as any).localStorage = {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => void store.set(key, value),
  };
  (globalThis as any).document = {
    documentElement: {
      style: {
        setProperty: (name: string, value: string) =>
          void applied.set(name, value),
      },
    },
  };
  return { store, applied };
}

test("choosing a size applies and remembers it", () => {
  const { store, applied } = mountBrowser();
  assert.equal(textSizeState.remembered(), "default");
  textSizeState.choose("large");
  assert.equal(applied.get("--text-scale"), "1.2");
  assert.equal(store.get(STORAGE_KEYS.textSize), "large");
  assert.equal(textSizeState.remembered(), "large");
});

test("an unknown stored size falls back to the default", () => {
  mountBrowser("toString");
  assert.equal(textSizeState.remembered(), "default");
});

test("the page's first paint uses the same key and scales", () => {
  const html = readFileSync(join(frontend, "index.html"), "utf8");
  assert.ok(html.includes(`"${STORAGE_KEYS.textSize}"`));
  assert.ok(
    html.includes(
      `{ small: ${TEXT_SCALES.small}, large: ${TEXT_SCALES.large} }`,
    ),
  );
});

test("the build scales fixed font sizes and leaves relative ones alone", () => {
  const { plugins } = createRequire(import.meta.url)(
    join(frontend, "config/web/postcss.config.cjs"),
  );
  const textScale = plugins.find(
    (plugin: { postcssPlugin?: string }) =>
      plugin.postcssPlugin === "remote-text-scale",
  );
  const scaled = (value: string, prop = "font-size") =>
    postcss([textScale])
      .process(`a{${prop}:${value}}`, { from: undefined })
      .css.slice(`a{${prop}:`.length, -1);
  assert.equal(scaled("13px"), "calc(13px * var(--text-scale, 1))");
  assert.equal(scaled("1rem"), "max(16px, calc(1rem * var(--text-scale, 1)))");
  assert.equal(
    scaled("1.25rem", "line-height"),
    "calc(1.25rem * var(--text-scale, 1))",
  );
  for (const relative of ["1.15em", "1.5", "inherit", "var(--size)"])
    assert.equal(scaled(relative), relative);
});
