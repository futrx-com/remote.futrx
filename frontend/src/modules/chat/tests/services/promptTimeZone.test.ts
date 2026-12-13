import assert from "node:assert/strict";
import { test } from "vitest";
import { promptTimeZone } from "@/modules/chat/services/promptTimeZone.ts";

test("reports the browser's IANA timezone", () => {
  const zone = promptTimeZone();
  assert.ok(zone.length > 0);
  assert.match(zone, /^[A-Za-z][A-Za-z0-9_+-]*(?:\/[A-Za-z0-9_+-]+)*$/);
});

test("reports nothing when the browser cannot name a timezone", () => {
  const resolved = Intl.DateTimeFormat;
  const broken = function broken() {
    return { resolvedOptions: () => ({}) } as unknown as Intl.DateTimeFormat;
  } as unknown as typeof Intl.DateTimeFormat;
  Object.defineProperty(Intl, "DateTimeFormat", {
    value: broken,
    configurable: true,
  });
  try {
    assert.equal(promptTimeZone(), "");
  } finally {
    Object.defineProperty(Intl, "DateTimeFormat", {
      value: resolved,
      configurable: true,
    });
  }
});

test("reports nothing when reading the timezone throws", () => {
  const resolved = Intl.DateTimeFormat;
  const broken = function broken() {
    throw new Error("no Intl here");
  } as unknown as typeof Intl.DateTimeFormat;
  Object.defineProperty(Intl, "DateTimeFormat", {
    value: broken,
    configurable: true,
  });
  try {
    assert.equal(promptTimeZone(), "");
  } finally {
    Object.defineProperty(Intl, "DateTimeFormat", {
      value: resolved,
      configurable: true,
    });
  }
});
