import { afterEach, expect, it, vi } from "vitest";
import { usePersistentStorage } from "@/core/hooks/usePersistentStorage";

afterEach(() => vi.unstubAllGlobals());

it("resolves the browser storage adapter through the shared hook", async () => {
  const values = new Map<string, string>();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => values.set(key, value),
    removeItem: (key: string) => values.delete(key),
  });

  const storage = usePersistentStorage();
  await storage.setItem("theme", "dark");
  expect(await storage.getItem("theme")).toBe("dark");
  await storage.removeItem("theme");
  expect(await storage.getItem("theme")).toBeNull();
});
