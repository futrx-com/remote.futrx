// Makes the pictures that Chrome and Android show when someone installs the app: ./app screenshots
import { mkdir, readdir, rm, writeFile } from "node:fs/promises";
import path from "node:path";

import { openPreview } from "../guardrails/preview.mjs";

const FORMS = { narrow: [390, 844, 2], wide: [1280, 800, 1] };
const MOST = 4;
const root = path.resolve(import.meta.dirname, "..");
const folder = path.join(root, "frontend", "public", "screenshots");

const preview = await openPreview(root);
try {
  await mkdir(folder, { recursive: true });
  for (const name of await readdir(folder)) {
    await rm(path.join(folder, name));
  }
  await preview.page.emulateMedia({ colorScheme: "light" });
  const addresses = preview.screens.filter((address) => !address.startsWith("/settings/") && address.split("/").length === 2).slice(0, MOST);
  for (const [index, address] of addresses.entries()) {
    for (const [form, [width, height, scale]] of Object.entries(FORMS)) {
      const [{ name, frame }] = await preview.show(address, [[width, height]]);
      const title = await frame.evaluate(() => document.querySelector("h1").textContent.trim().toLowerCase().replace(/[^\p{L}\p{N}]+/gu, "-"));
      await writeFile(path.join(folder, `${form}-${index + 1}-${title}.${width * scale}x${height * scale}.png`), await preview.picture(name, scale));
    }
  }
  console.log(`Made ${addresses.length * 2} pictures in frontend/public/screenshots.`);
} finally {
  await preview.close();
}
