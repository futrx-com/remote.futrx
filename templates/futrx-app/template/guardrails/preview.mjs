// Starts a temporary copy of the built app with sample data and opens it in the project's shared Chrome, in a tab of its own.
import { spawn } from "node:child_process";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { createServer } from "node:net";
import os from "node:os";
import path from "node:path";

import { samples } from "./sample-data.mjs";

const CHROME = process.env.FUTRX_CHROME ?? "http://127.0.0.1:9222";
const pause = (ms) => new Promise((done) => setTimeout(done, ms));

const freePort = () =>
  new Promise((resolve, reject) => {
    const server = createServer().once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    });
  });

// Your data is never touched: it runs on another port with an empty folder.
async function startApp(root) {
  const data = await mkdtemp(path.join(os.tmpdir(), "app-preview-"));
  const port = await freePort();
  const app = spawn(path.join(root, "bin", "app"), { cwd: root, env: { PATH: process.env.PATH, HOME: data, APP_DATA: data, APP_PREVIEW: "1", PORT: String(port) }, stdio: ["ignore", "ignore", "pipe"] });
  let log = "";
  app.stderr.on("data", (text) => (log += text));
  const url = `http://127.0.0.1:${port}`;
  const ended = new Promise((done) => app.once("exit", done));
  const stop = async () => {
    app.kill("SIGTERM");
    await ended;
    await rm(data, { recursive: true, force: true });
  };
  for (let tries = 0; ; tries += 1) {
    if (await fetch(`${url}/healthz`).then((response) => response.ok, () => false)) {
      break;
    }
    if (tries > 60 || app.exitCode !== null) {
      await stop();
      throw new Error(`The temporary app did not start:\n${log}`);
    }
    await pause(100);
  }
  const made = [];
  for (const [address, body] of samples) {
    const content = typeof body === "function" ? { body: await body(root) } : { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
    const response = await fetch(url + address, { method: "POST", ...content });
    if (!response.ok) {
      await stop();
      throw new Error(`guardrails/sample-data.mjs: ${address} answered ${await response.text()}`);
    }
    const answer = await response.json();
    made.push({ address, ...(Array.isArray(answer) ? answer[0] : answer) });
  }
  return { url, made, stop, log: () => log };
}

// Every screen in registry.ts, with the first sample where an address needs an id.
async function screensOf(root, made) {
  const registry = await readFile(path.join(root, "frontend", "src", "screens", "registry.ts"), "utf8");
  return [...registry.matchAll(/path: "([^"]+)"/g)].flatMap(([, address]) => {
    if (!address.includes("/:")) {
      return [address];
    }
    const place = `/api${address.split("/:")[0]}`;
    const sample = made.find((item) => item.address === place || item.address === `${place}s`);
    return sample ? [address.replace(/:\w+/, sample.id)] : [];
  });
}

export async function openPreview(root) {
  const { chromium } = createRequire(path.join(root, "frontend", "package.json"))("playwright-core");
  const app = await startApp(root);
  let browser;
  let page;
  const close = async () => {
    // Leaves nothing of the temporary app behind in the shared browser.
    await page?.evaluate(async () => {
      await Promise.all((await navigator.serviceWorker.getRegistrations()).map((item) => item.unregister()));
      await Promise.all((await caches.keys()).map((name) => caches.delete(name)));
      localStorage.clear();
    }).catch(() => {});
    await page?.close().catch(() => {});
    await browser?.close(); // Only disconnects. Chrome stays open for everyone else.
    await app.stop();
  };
  try {
    browser = await chromium.connectOverCDP(CHROME, { timeout: 20_000 });
    page = await browser.contexts()[0].newPage();
    page.setDefaultTimeout(15_000);
    await page.goto(`${app.url}/healthz`);
  } catch (error) {
    await close();
    throw new Error(`The project's browser at ${CHROME} can't be used: ${error.message.split("\n")[0]}`);
  }

  // Each size is a frame, because the window itself is shared and must keep its size.
  async function show(address, sizes) {
    await page.evaluate(
      async ([src, list]) => {
        document.body.style.margin = "0";
        document.body.replaceChildren(
          ...list.map(([width, height]) => {
            const frame = document.createElement("iframe");
            Object.assign(frame, { src, name: `${width}x${height}` });
            frame.style.cssText = `display:block;border:0;width:${width}px;height:${height}px`;
            return frame;
          })
        );
      },
      [address, sizes]
    );
    return Promise.all(
      sizes.map(async ([width, height]) => {
        const name = `${width}x${height}`;
        let frame;
        for (let tries = 0; !(frame = page.frames().find((item) => item.name() === name && item.url().startsWith(app.url))) && tries < 100; tries += 1) {
          await pause(50);
        }
        await frame.waitForSelector("main .page > *, main .state");
        await frame.waitForFunction(() => !document.querySelector("main .spinner"));
        await pause(350); // Movement has ended.
        return { name, frame, width, height };
      })
    );
  }

  async function picture(name, scale = 1) {
    const box = await page.locator(`iframe[name="${name}"]`).evaluate((frame) => ({ x: frame.offsetLeft, y: frame.offsetTop, width: frame.offsetWidth, height: frame.offsetHeight }));
    const session = await page.context().newCDPSession(page);
    const { data } = await session.send("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip: { ...box, scale } });
    await session.detach();
    return Buffer.from(data, "base64");
  }

  return { page, app, screens: await screensOf(root, app.made), show, picture, close };
}
