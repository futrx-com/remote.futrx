// Makes every color and icon from "color" and "icon" in app.json: ./app brand
// "icon" is a name from lucide.dev/icons. To use your own drawing instead, put a square icon.svg in frontend/ first.
// Files get new names with each change, because phones remember an icon by its address.
import { createHash } from "node:crypto";
import { existsSync } from "node:fs";
import { mkdir, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";
import { pathToFileURL } from "node:url";

import { palette } from "./colors.mjs";

const root = path.resolve(import.meta.dirname, "..");
const frontend = path.join(root, "frontend");
const require = createRequire(path.join(frontend, "package.json"));
const sharp = require("sharp");
const app = JSON.parse(await readFile(path.join(root, "app.json"), "utf8"));

const colors = palette(app.color);
const glyph = await drawing(app.icon);
const own = path.join(frontend, "icon.svg");
const art = existsSync(own) ? (await readFile(own, "utf8")) : picture(glyph, colors.icon);
const version = createHash("sha256").update(art).update(JSON.stringify(colors)).digest("hex").slice(0, 8);
const icons = path.join(frontend, "public", "icons");
const launch = path.join(frontend, "public", "launch");

// iPhone screens as [width, height, pixel ratio]. iOS needs an exact match for each one.
const SCREENS = [
  [375, 667, 2], [414, 896, 2], [375, 812, 3], [390, 844, 3], [393, 852, 3], [402, 874, 3],
  [414, 896, 3], [420, 912, 3], [428, 926, 3], [430, 932, 3], [440, 956, 3]
];

for (const folder of [icons, launch]) {
  await mkdir(folder, { recursive: true });
  for (const name of await readdir(folder)) {
    await rm(path.join(folder, name));
  }
}
const full = (size) => sharp(Buffer.from(art), { density: 144 }).resize(size, size);
const round = async (size) => {
  const corner = Buffer.from(`<svg width="${size}" height="${size}"><rect width="${size}" height="${size}" rx="${size * 0.235}"/></svg>`);
  return sharp(await full(size).png().toBuffer()).composite([{ input: corner, blend: "dest-in" }]);
};
await Promise.all([
  ...[48, 192, 512].map(async (size) => (await round(size)).png({ compressionLevel: 9 }).toFile(path.join(icons, `icon-${size}.${version}.png`))),
  ...[192, 512].map((size) => full(size).removeAlpha().png({ compressionLevel: 9 }).toFile(path.join(icons, `maskable-${size}.${version}.png`))),
  full(180).removeAlpha().png({ compressionLevel: 9 }).toFile(path.join(icons, `apple-touch-icon.${version}.png`)),
  // Android draws this one in a single color.
  sharp(Buffer.from(`<svg xmlns="http://www.w3.org/2000/svg" width="96" height="96" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${glyph}</svg>`))
    .png()
    .toFile(path.join(icons, `badge.${version}.png`)),
  writeFile(path.join(icons, `icon.${version}.svg`), art.replace(/<svg /, '<svg style="border-radius:23.5%" '))
]);
await Promise.all(
  SCREENS.map(async ([width, height, ratio]) =>
    sharp({ create: { width: width * ratio, height: height * ratio, channels: 3, background: colors.light.page } })
      .composite([{ input: await (await round(104 * ratio)).png().toBuffer() }])
      .png({ palette: true })
      .toFile(path.join(launch, `${width}x${height}@${ratio}.${version}.png`))
  )
);

const block = (selector, values, scheme) => `${selector} {\n  color-scheme: ${scheme};\n${Object.entries(values).map(([name, value]) => `  --${name}: ${value};`).join("\n")}\n}\n`;
await writeFile(
  path.join(frontend, "src", "core", "styles", "brand.css"),
  `/* Made by ./app brand from the color in app.json. Do not edit. */\n${block(":root", colors.light, "light")}\n${block(':root[data-theme="dark"]', colors.dark, "dark")}`
);
await writeFile(
  path.join(frontend, "brand.json"),
  `${JSON.stringify({ version, light: colors.light.page, dark: colors.dark.page, launch: SCREENS.map(([width, height, ratio]) => ({ width, height, ratio })) }, null, 2)}\n`
);
console.log(`Icons and colors made (${version}).`);

async function drawing(name) {
  const file = path.join(frontend, "node_modules", "lucide-react", "dist", "esm", "icons", `${name}.mjs`);
  if (!/^[a-z0-9-]+$/.test(name ?? "") || !existsSync(file)) {
    throw new Error(`lucide.dev has no icon called "${name}". Pick another name in app.json.`);
  }
  const { __iconNode: parts } = await import(pathToFileURL(file).href);
  return parts.map(([tag, { key, ...attributes }]) => `<${tag} ${Object.entries(attributes).map(([key, value]) => `${key}="${value}"`).join(" ")}/>`).join("");
}

// The drawing stays in the middle, so round and square icon shapes never cut it off.
function picture(parts, { from, to, glow, ink }) {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="512" height="512" viewBox="0 0 512 512">
<defs>
<linearGradient id="a" x1="0" y1="0" x2="1" y2="1"><stop stop-color="${from}"/><stop offset="1" stop-color="${to}"/></linearGradient>
<radialGradient id="b" cx=".28" cy="0" r=".78"><stop stop-color="${glow}" stop-opacity=".58"/><stop offset="1" stop-color="${glow}" stop-opacity="0"/></radialGradient>
<linearGradient id="reflection" x2="0" y2="1"><stop stop-color="#fff" stop-opacity=".46"/><stop offset="1" stop-color="#fff" stop-opacity=".04"/></linearGradient>
</defs>
<rect width="512" height="512" fill="url(#a)"/><rect width="512" height="512" fill="url(#b)"/>
<path fill="url(#reflection)" d="M0 0H512V130Q300 42 0 202Z"/>
<g fill="none" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.9" transform="translate(112 112) scale(12)">
<g stroke="${to}" stroke-opacity=".45" transform="translate(0 .7)">${parts}</g><g stroke="${ink}">${parts}</g>
</g>
</svg>`;
}
