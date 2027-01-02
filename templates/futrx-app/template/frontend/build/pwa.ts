// Makes the build an installable app: manifest, page head, offline worker, and small copies of every file.
// Everything comes from app.json and brand.json, so a name or color is only written down once.
import { createHash } from "node:crypto";
import { existsSync } from "node:fs";
import { readFile, readdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { promisify } from "node:util";
import { brotliCompress, constants, gzip } from "node:zlib";
import type { HtmlTagDescriptor, Plugin } from "vite";

interface AppInfo {
  name: string;
  slug: string;
  description: string;
  language: string;
  categories: string[];
  shortcuts: { name: string; url: string }[];
}

interface Brand {
  version: string;
  light: string;
  dark: string;
  launch: { width: number; height: number; ratio: number }[];
}

// The folder Vite builds. Everything is read from there, so Remote can also run this file from its own copy.
let frontend = "";
const json = async <T>(file: string): Promise<T> => JSON.parse(await readFile(path.join(frontend, file), "utf8"));

function head(app: AppInfo, brand: Brand, appleIcon: string): HtmlTagDescriptor[] {
  const meta = (name: string, content: string, more = {}): HtmlTagDescriptor => ({ tag: "meta", attrs: { name, content, ...more }, injectTo: "head" });
  const link = (rel: string, href: string, more = {}): HtmlTagDescriptor => ({ tag: "link", attrs: { rel, href, ...more }, injectTo: "head" });
  const icon = (name: string, ending = "png") => `/icons/${name}.${brand.version}.${ending}`;
  return [
    { tag: "title", children: app.name, injectTo: "head" },
    meta("description", app.description),
    meta("theme-color", brand.light, { media: "(prefers-color-scheme: light)" }),
    meta("theme-color", brand.dark, { media: "(prefers-color-scheme: dark)" }),
    meta("mobile-web-app-capable", "yes"),
    meta("apple-mobile-web-app-title", app.name),
    meta("build", "%BUILD%"),
    meta("built", new Date().toISOString()),
    // Remote's sign-in cookie is needed here too, and browsers leave it off manifest requests by default.
    link("manifest", "/manifest.webmanifest", { crossorigin: "use-credentials" }),
    link("icon", icon("icon", "svg"), { type: "image/svg+xml" }),
    link("icon", icon("icon-48"), { type: "image/png", sizes: "48x48" }),
    // Inside the page, because iPhones fetch a linked icon without Remote's sign-in cookie.
    link("apple-touch-icon", `data:image/png;base64,${appleIcon}`),
    ...brand.launch.map(({ width, height, ratio }) =>
      link("apple-touch-startup-image", `/launch/${width}x${height}@${ratio}.${brand.version}.png`, {
        media: `(device-width: ${width}px) and (device-height: ${height}px) and (-webkit-device-pixel-ratio: ${ratio}) and (orientation: portrait)`
      })
    ),
    { tag: "script", attrs: { src: `/theme.js?${brand.version}` }, injectTo: "head" },
    {
      tag: "style",
      injectTo: "head",
      children: `.boot{position:fixed;inset:0;display:grid;place-items:center}.boot img{border-radius:25px}html{background:${brand.light}}html[data-theme=dark]{background:${brand.dark}}`
    }
  ];
}

async function manifest(app: AppInfo, brand: Brand) {
  const icon = (name: string, size: number, purpose = "any") => ({ src: `/icons/${name}-${size}.${brand.version}.png`, sizes: `${size}x${size}`, type: "image/png", purpose });
  const folder = path.join(frontend, "public", "screenshots");
  const pictures = existsSync(folder) ? (await readdir(folder)).filter((name) => name.endsWith(".png")).sort() : [];
  return {
    id: "/",
    name: app.name,
    short_name: app.name,
    description: app.description,
    lang: app.language,
    dir: "auto",
    start_url: "/",
    scope: "/",
    display: "standalone",
    background_color: brand.light,
    theme_color: brand.light,
    categories: app.categories,
    launch_handler: { client_mode: ["navigate-existing", "auto"] },
    icons: [icon("icon", 192), icon("icon", 512), icon("maskable", 192, "maskable"), icon("maskable", 512, "maskable")],
    shortcuts: app.shortcuts.slice(0, 4).map((shortcut) => ({ ...shortcut, icons: [icon("icon", 192)] })),
    // Names look like wide-1-home.1280x800.png. Chrome shows them when it offers to install the app.
    screenshots: pictures.map((name) => {
      const [, form, label = "", sizes] = name.match(/^(wide|narrow)-\d+-(.+)\.(\d+x\d+)\.png$/) ?? [];
      return { src: `/screenshots/${name}`, sizes, type: "image/png", form_factor: form, label: label.replaceAll("-", " ") };
    })
  };
}

async function filesIn(folder: string): Promise<string[]> {
  const entries = await readdir(folder, { recursive: true, withFileTypes: true });
  return entries.filter((entry) => entry.isFile()).map((entry) => `/${path.relative(folder, path.join(entry.parentPath, entry.name))}`).sort();
}

const brotli = promisify(brotliCompress);
const zip = promisify(gzip);

async function compress(file: string) {
  const content = await readFile(file);
  if (content.length < 1000) {
    return;
  }
  await Promise.all([
    brotli(content, { params: { [constants.BROTLI_PARAM_QUALITY]: 11 } }).then((small) => writeFile(`${file}.br`, small)),
    zip(content, { level: 9 }).then((small) => writeFile(`${file}.gz`, small))
  ]);
}

export function pwa(): Plugin {
  let dist = "";
  return {
    name: "pwa",
    apply: "build",
    configResolved(config) {
      frontend = config.root;
      dist = path.resolve(config.root, config.build.outDir);
    },
    async transformIndexHtml(html) {
      const [app, brand] = await Promise.all([json<AppInfo>("../app.json"), json<Brand>("brand.json")]);
      const appleIcon = await readFile(path.join(frontend, "public", "icons", `apple-touch-icon.${brand.version}.png`), "base64");
      return { html: html.replace("%ICON%", `/icons/icon-192.${brand.version}.png`).replace('lang="en"', `lang="${app.language}"`), tags: head(app, brand, appleIcon) };
    },
    async closeBundle() {
      const [app, brand] = await Promise.all([json<AppInfo>("../app.json"), json<Brand>("brand.json")]);
      await writeFile(path.join(dist, "manifest.webmanifest"), JSON.stringify(await manifest(app, brand), null, 2));
      const worker = await readFile(path.join(frontend, "build", "service-worker.js"), "utf8");
      const page = await readFile(path.join(dist, "index.html"), "utf8");
      const files = await filesIn(dist);
      const small = files.filter((file) => /\.(css|html|js|json|svg|txt|webmanifest)$/.test(file));
      // Any change to any file makes a new build.
      const hash = createHash("sha256").update(worker);
      for (const file of files) {
        hash.update(file).update(await readFile(path.join(dist, file)));
      }
      const build = hash.digest("hex").slice(0, 12);
      const kept = files.filter((file) => file.startsWith("/assets/") || file.endsWith(".woff2") || file === "/theme.js" || /^\/icons\/icon-(48|192)\./.test(file) || file === `/icons/icon.${brand.version}.svg`);
      await Promise.all([
        writeFile(path.join(dist, "build.txt"), build),
        writeFile(path.join(dist, "index.html"), page.replaceAll("%BUILD%", build)),
        writeFile(
          path.join(dist, "sw.js"),
          worker.replace('"%BUILD%"', JSON.stringify(build)).replace('"%FILES%"', JSON.stringify(kept)).replace('"%ICON%"', JSON.stringify(`/icons/icon-192.${brand.version}.png`)).replace('"%NAME%"', JSON.stringify(app.name))
        )
      ]);
      await Promise.all([...small, "/sw.js"].map((file) => compress(path.join(dist, file))));
    }
  };
}
