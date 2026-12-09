import assert from "node:assert/strict";
import { test } from "vitest";
import { browserDeviceId } from "../browserDevice.ts";

test("the Browser drawer and chat stream read the same stored profile ID", () => {
  const previous = Object.getOwnPropertyDescriptor(globalThis, "localStorage");
  const values = new Map([
    ["remote.browser.device", "9f821c91-9bb0-4c6d-be77-c60e3f89591e"],
  ]);
  Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: {
      getItem: (key: string) => values.get(key) ?? null,
      setItem: (key: string, value: string) => values.set(key, value),
      removeItem: (key: string) => values.delete(key),
    },
  });
  try {
    const fromChat = browserDeviceId();
    const fromDrawer = browserDeviceId();
    assert.equal(fromChat, "9f821c91-9bb0-4c6d-be77-c60e3f89591e");
    assert.equal(fromDrawer, fromChat);
  } finally {
    if (previous) Object.defineProperty(globalThis, "localStorage", previous);
    else Reflect.deleteProperty(globalThis, "localStorage");
  }
});
