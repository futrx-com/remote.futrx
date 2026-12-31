import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { resolve } from "node:path";
import { FRONTEND_BUILD } from "../../src/core/constants/build.ts";

// Vite writes the built bundle into backend/public/ at build time.
// Go's //go:embed public (inside backend/) picks it up at the next `go build`.
const outDir = resolve(__dirname, "../../../backend/public");

export default defineConfig({
  plugins: [react(), frontendBuildStamp(), futrxAppArchive()],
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
    alias: [{ find: "@", replacement: resolve(__dirname, "../../src") }],
  },
  build: {
    outDir,
    emptyOutDir: true,
    sourcemap: false,
    target: "es2020",
    chunkSizeWarningLimit: 600,
  },
  server: {
    port: 5174,
    proxy: {
      // Dev: Vite serves the SPA, Go (on :7682 locally) handles API + WS.
      "/api": "http://127.0.0.1:7682",
      "/ws": { target: "ws://127.0.0.1:7682", ws: true },
    },
  },
});

// Stamps the build so an open page can tell it has been superseded (see
// src/core/constants/build.ts). The stamp hashes the finished index.html, whose script
// and stylesheet names carry content hashes of everything they load; it is
// then written into that page as a meta tag and beside it as the manifest.
function frontendBuildStamp(): Plugin {
  return {
    name: "remote-frontend-build-stamp",
    apply: "build",
    enforce: "post",
    generateBundle(_options, bundle) {
      const page = bundle["index.html"];
      if (page?.type !== "asset") {
        this.error(
          "index.html is missing from the bundle, so the build cannot be stamped",
        );
      }
      const html = String(page.source);
      const build = createHash("sha256")
        .update(html)
        .digest("hex")
        .slice(0, 16);
      page.source = html.replace(
        "</head>",
        `  <meta name="${FRONTEND_BUILD.metaName}" content="${build}" />\n  </head>`,
      );
      this.emitFile({
        type: "asset",
        fileName: FRONTEND_BUILD.manifestFile,
        source: `${JSON.stringify({ build })}\n`,
      });
    },
  };
}

// Packs the FutrX app template next to the other agent references. Agents
// download it only when they create an app, so projects don't each hold a copy
// that Remote would have to check before every turn.
function futrxAppArchive(): Plugin {
  return {
    name: "remote-futrx-app-archive",
    apply: "build",
    closeBundle() {
      execFileSync("tar", [
        "--exclude=node_modules",
        "-czf",
        resolve(outDir, "agent-references/futrx-app.tar.gz"),
        "-C",
        resolve(__dirname, "../../../templates/futrx-app"),
        "new-app.mjs",
        "template",
      ]);
    },
  };
}
