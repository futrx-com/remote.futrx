import { fileURLToPath } from "node:url";
import { defineConfig } from "vitest/config";
import { platformSeams } from "./config/platformSeams";

// Kept apart from vite.config.ts: tests need the "@" alias, not the build plugins.
export default defineConfig({
  resolve: {
    extensions: [
      ".web.tsx",
      ".web.ts",
      ".mjs",
      ".js",
      ".mts",
      ".ts",
      ".jsx",
      ".tsx",
      ".json",
    ],
    alias: [
      ...platformSeams("web"),
      {
        find: "@",
        replacement: fileURLToPath(new URL("./src", import.meta.url)),
      },
    ],
  },
  test: {
    environment: "node",
    include: ["src/**/*.test.{ts,tsx,mjs}"],
    restoreMocks: true,
    coverage: {
      provider: "v8",
      reporter: ["lcovonly", "text-summary"],
      reportsDirectory: "coverage",
    },
  },
});
