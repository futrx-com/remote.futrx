import { defineConfig } from "vite";

import { pwa } from "./build/pwa.ts";

export default defineConfig({
  plugins: [pwa()],
  build: { target: ["chrome111", "safari16.4", "firefox121"], assetsInlineLimit: 0, reportCompressedSize: false }
});
