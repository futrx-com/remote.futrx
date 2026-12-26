import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { resolve } from "node:path";

// Builds the connect screen into dist/, which the app bundles. Run it from
// frontend/, so Tailwind finds the sources.
export default defineConfig({
  root: __dirname,
  publicDir: false,
  plugins: [react()],
  resolve: {
    extensions: [
      ".desktop.tsx",
      ".desktop.ts",
      ".mjs",
      ".js",
      ".mts",
      ".ts",
      ".jsx",
      ".tsx",
      ".json",
    ],
    alias: [{ find: "@", replacement: resolve(__dirname, "../../src") }],
  },
  build: {
    outDir: resolve(__dirname, "dist"),
    emptyOutDir: true,
    target: "es2020",
  },
  server: { port: 5175, strictPort: true },
});
