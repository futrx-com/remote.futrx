// Looks at the finished build: can it be installed everywhere, does it open offline?
import { existsSync } from "node:fs";
import { readFile, readdir } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";

const DESCRIPTION = 300;

export async function checkPwa(root, dist = path.join(root, "frontend", "dist")) {
  const findings = [];
  const report = (file, message) => findings.push({ rule: "pwa", file: `frontend/dist/${file}`, line: 1, message });
  if (!existsSync(path.join(dist, "index.html"))) {
    report("", "Nothing is built yet. Run ./app build");
    return findings;
  }
  const sharp = createRequire(path.join(root, "frontend", "package.json"))("sharp");
  const text = (name) => readFile(path.join(dist, name), "utf8");
  const [page, worker, build, manifest] = [await text("index.html"), await text("sw.js"), await text("build.txt"), JSON.parse(await text("manifest.webmanifest"))];

  for (const name of ["id", "name", "short_name", "description", "start_url", "scope", "display", "background_color", "theme_color", "lang"]) {
    if (!manifest[name]) {
      report("manifest.webmanifest", `${name} is missing. Fill in app.json and build again`);
    }
  }
  if (manifest.short_name?.length > 15) {
    report("manifest.webmanifest", "The name is too long to fit under an icon. Use at most 15 letters");
  }
  if (manifest.description?.length > DESCRIPTION) {
    report("manifest.webmanifest", `The description is too long. Use at most ${DESCRIPTION} letters`);
  }
  const picture = async (src, sizes) => {
    const file = path.join(dist, src.split("?")[0]);
    if (!existsSync(file)) {
      report(src, "This picture is missing. Run ./app brand");
      return null;
    }
    const info = await sharp(file).metadata();
    if (sizes && `${info.width}x${info.height}` !== sizes) {
      report(src, `Is ${info.width}x${info.height} instead of ${sizes}`);
    }
    return info;
  };
  for (const [size, purpose] of [["192x192", "any"], ["512x512", "any"], ["512x512", "maskable"]]) {
    if (!manifest.icons.some((icon) => icon.sizes === size && icon.purpose === purpose)) {
      report("manifest.webmanifest", `An icon of ${size} for "${purpose}" is missing`);
    }
  }
  for (const { src, sizes, purpose } of manifest.icons) {
    const info = await picture(src, sizes);
    if (info?.hasAlpha && purpose === "maskable") {
      report(src, "This icon must not be see-through. Android puts it in its own shape");
    }
  }
  const shapes = new Map();
  for (const { src, sizes, form_factor: form } of manifest.screenshots ?? []) {
    const info = await picture(src, sizes);
    if (!form || !info || Math.min(info.width, info.height) < 320 || Math.max(info.width, info.height) > 3840 || Math.max(info.width, info.height) > 2.3 * Math.min(info.width, info.height)) {
      report(src, "Pictures for installing are named like wide-1-home.1280x800.png, 320 to 3840 pixels, and not much longer than wide");
    }
    shapes.set(form, (shapes.get(form) ?? new Set()).add(info && (info.width / info.height).toFixed(3)));
  }
  shapes.forEach((ratios, form) => ratios.size > 1 && report("manifest.webmanifest", `All ${form} pictures need the same shape`));

  const apple = page.match(/rel="apple-touch-icon"[^>]*href="data:image\/png;base64,([^"]+)"/)?.[1];
  const appleIcon = apple && (await sharp(Buffer.from(apple, "base64")).metadata());
  if (appleIcon?.width !== 180 || appleIcon.height !== 180 || appleIcon.hasAlpha) {
    report("index.html", "iPhones need an icon of 180x180 inside the page (a data: address) that is not see-through. Run ./app brand");
  }
  for (const [, sizes, src] of page.matchAll(/rel="apple-touch-startup-image"[^>]*?(?:device-width: (?:\d+)px[^>]*?)?()href="([^"]+)"/g)) {
    await picture(src, sizes || undefined);
  }
  const needs = { "viewport-fit=cover": "the space around the notch", 'rel="manifest"': "the manifest", 'name="theme-color"': "the color of the status bar", 'crossorigin="use-credentials"': "the sign-in for the manifest", "<title>": "a title", "apple-touch-startup-image": "launch pictures for iPhones", 'type="image/svg+xml"': "the tab icon" };
  for (const [part, what] of Object.entries(needs)) {
    if (!page.includes(part)) {
      report("index.html", `The page lacks ${what} (${part})`);
    }
  }
  if (/user-scalable=no|maximum-scale/.test(page)) {
    report("index.html", "People must be able to zoom in");
  }
  if (/%[A-Z]+%/.test(page + worker) || !page.includes(build) || !worker.includes(build)) {
    report("index.html", "The build is not complete. Run ./app build again");
  }
  const kept = JSON.parse(worker.match(/const FILES = (\[.*?\]);/)?.[1] ?? "[]");
  kept.filter((file) => !existsSync(path.join(dist, file))).forEach((file) => report("sw.js", `${file} is kept for offline use but does not exist`));

  const scripts = (await readdir(path.join(dist, "assets"))).filter((name) => name.endsWith(".js"));
  scripts.filter((name) => !kept.includes(`/assets/${name}`)).forEach((name) => report("sw.js", `${name} is not kept for offline use`));
  return findings;
}
