// Opens every screen in a real browser and looks for what people would notice: ./app browser
// Pictures of all screens are in .cache/browser afterwards. Look at them: no check sees whether it is beautiful.
import { mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";

import { openPreview } from "./preview.mjs";

const SIZES = [[360, 740], [390, 844], [820, 1180], [1280, 800], [1920, 1080]];
const ACCESS = ["360x740", "1280x800"]; // These two are also checked for screen readers and contrast.
const root = path.resolve(import.meta.dirname, "..");
const rules = JSON.parse(await readFile(path.join(import.meta.dirname, "rules.json"), "utf8"));
const axe = await readFile(createRequire(path.join(root, "frontend", "package.json")).resolve("axe-core/axe.min.js"), "utf8");
const pictures = path.join(root, ".cache", "browser");

// Runs inside the page.
function look(tapPixels) {
  const problems = [];
  const describe = (element) => `<${element.tagName.toLowerCase()} ${element.className?.baseVal ?? element.className ?? ""}> "${(element.getAttribute("aria-label") ?? element.textContent ?? "").trim().slice(0, 40)}"`;
  const seen = (element) => element.checkVisibility({ opacityProperty: false, visibilityProperty: true }) && element.getClientRects().length > 0;
  for (const area of [document.documentElement, ...document.querySelectorAll(".scroll, .top, .nav, .bottom")]) {
    if (area.scrollWidth > area.clientWidth + 1) {
      const wide = [...area.querySelectorAll("*")].filter((element) => element.getBoundingClientRect().right > innerWidth + 1 && seen(element)).at(-1);
      problems.push(`scrolls sideways${wide ? ` because of ${describe(wide)}` : ""}`);
    }
  }
  for (const element of document.querySelectorAll("a, button, input, textarea, select, [role=button]")) {
    if (!seen(element) || element.matches(".skip") || (element.matches("a") && element.closest("p"))) {
      continue;
    }
    const { width, height } = (element.closest("label") ?? element).getBoundingClientRect();
    if (Math.min(width, height) < tapPixels - 0.5) {
      problems.push(`${describe(element)} is ${Math.round(width)}x${Math.round(height)}, too small to tap`);
    }
    if (element.matches("input:not([type=checkbox], [type=radio]), textarea, select") && Number.parseFloat(getComputedStyle(element).fontSize) < 16) {
      problems.push(`${describe(element)} has text under 16 px, so iPhones zoom in on it`);
    }
  }
  const menu = document.querySelector(".nav")?.getBoundingClientRect();
  if (menu && (menu.bottom > innerHeight + 1 || menu.right > innerWidth + 1)) {
    problems.push("the menu is not completely on the screen");
  }
  if (document.querySelectorAll("h1").length !== 1) {
    problems.push("needs exactly one title");
  }
  return [...new Set(problems)];
}

await rm(pictures, { recursive: true, force: true });
await mkdir(pictures, { recursive: true });
const problems = new Set();

// Each color scheme has its own tab and its own temporary app, so both are looked at together.
async function review(colorScheme, alsoOffline) {
  const preview = await openPreview(root);
  const { page, screens } = preview;
  const place = { now: "" };
  page.on("pageerror", (error) => problems.add(`${place.now}: the code crashed: ${error.message}`));
  page.on("console", (message) => message.type() === "error" && problems.add(`${place.now}: the browser reports: ${message.text().slice(0, 200)}`));
  page.on("response", (response) => response.status() >= 400 && problems.add(`${place.now}: ${new URL(response.url()).pathname} answered ${response.status()}`));
  try {
    await page.emulateMedia({ colorScheme });
    for (const address of screens) {
      place.now = `${address} in ${colorScheme}`;
      await lookAt(preview, address, colorScheme, place.now);
    }
    if (alsoOffline) {
      place.now = "offline";
      await withoutConnection(preview);
    }
  } catch (error) {
    problems.add(`${place.now}: ${error.message.split("\n")[0]}`);
  } finally {
    await preview.close();
  }
  return screens.length;
}

async function lookAt(preview, address, colorScheme, where) {
  for (const { name, frame } of await preview.show(address, SIZES)) {
    (await frame.evaluate(look, rules.tapPixels)).forEach((problem) => problems.add(`${where} at ${name}: ${problem}`));
    if (ACCESS.includes(name)) {
      await frame.evaluate(axe);
      const { violations } = await frame.evaluate(() => window.axe.run(document, { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "best-practice"] }));
      violations.forEach(({ help, nodes }) => problems.add(`${where} at ${name}: ${help}: ${nodes[0].html.slice(0, 120)}`));
    }
    const file = `${colorScheme}-${name}-${address.replace(/[A-Z0-9]{20,}/, "one").replaceAll("/", "_").slice(1) || "home"}.png`;
    await writeFile(path.join(pictures, file), await preview.picture(name));
  }
}

// The server is really gone here.
async function withoutConnection({ page, app, screens, show, picture }) {
  await page.evaluate(() => navigator.serviceWorker.ready);
  const texts = new Map();
  for (const address of screens) {
    const [{ frame }] = await show(address, [SIZES[1]]);
    texts.set(address, await frame.evaluate(() => document.querySelector("h1").textContent));
  }
  const [{ frame: before }] = await show(screens[0], [SIZES[1]]);
  if (!(await before.evaluate(() => Boolean(navigator.serviceWorker.controller)))) {
    problems.add("offline: the worker that opens the app without a connection doesn't run");
  }
  page.removeAllListeners("console");
  page.removeAllListeners("response");
  await app.stop();
  for (const address of screens) {
    const [{ frame }] = await show(address, [SIZES[1]]);
    const now = await frame.evaluate(() => ({ title: document.querySelector("h1")?.textContent, empty: [...document.querySelectorAll(".state h2")].map((item) => item.textContent) }));
    if (now.title !== texts.get(address) || now.empty.includes("No connection") || now.empty.includes("This didn't load")) {
      problems.add(`${address} does not open without a connection`);
    }
    if (address === screens[0]) {
      await writeFile(path.join(pictures, "offline-home.png"), await picture("390x844"));
    }
  }
}

const [count] = await Promise.all([review("light", true), review("dark", false)]).catch((error) => {
  problems.add(error.message);
  return [0];
});
problems.forEach((problem) => console.log(problem));
console.log(problems.size ? `\n${problems.size} to fix.` : `${count} screens look right at ${SIZES.length} sizes, light and dark, and open without a connection. Pictures: .cache/browser`);
process.exitCode = problems.size ? 1 : 0;
