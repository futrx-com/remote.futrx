#!/usr/bin/env node
// Makes a new FutrX app and starts it.
//
//   new-app.mjs "Recipes" --host remote.example.com --about "Everything our family cooks" --icon chef-hat --modules recipes:chef-hat,shopping-lists:shopping-cart
//
// Options
//   --host       the Remote server's hostname, needed for the app's address
//   --about      one sentence, shown when the app is installed
//   --icon       any name from lucide.dev/icons (default: sparkles)
//   --color      the base color for the palette and app artwork (default: #2453ea)
//   --modules    parts to start with, plural names, each with its own screens and table. "recipes:chef-hat" sets its icon
//   --folder     where to put it (default: /workspace/<name>)
//   --port       default: the first free one from 3100
//   --no-start   only make the files, don't install or start it
//   --package    source for a Remote application. Remote gives it an address and runs it, so this needs
//                --folder, and skips --host, the port, version history and starting
import { execFileSync } from "node:child_process";
import { existsSync } from "node:fs";
import { chmod, cp, mkdir, readFile, readdir, rename, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import os from "node:os";
import path from "node:path";
import { parseArgs } from "node:util";

const template = path.join(import.meta.dirname, "template");
const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    about: { type: "string" }, icon: { type: "string", default: "sparkles" }, color: { type: "string", default: "#2453ea" }, modules: { type: "string", default: "" },
    folder: { type: "string" }, port: { type: "string" }, host: { type: "string", default: "" }, "no-start": { type: "boolean" }, package: { type: "boolean" }
  }
});

function stop(message) {
  console.error(message);
  process.exit(1);
}

const list = (text) => text.split(",").map((item) => item.trim()).filter(Boolean);
const name = positionals.join(" ").trim();
if (!/^[\p{L}\p{N}][\p{L}\p{N} .'-]{0,29}$/u.test(name)) {
  stop('What is the app called? For example: new-app.mjs "Recipes". Letters, numbers and spaces, at most 30.');
}
const slug = name.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
if (!slug) {
  stop("Use at least one letter from a to z in the name, because it is also the name of the folder.");
}
const about = values.about?.trim() || `${name}, made with FutrX.`;
if (/[<>"\\\n]/.test(about) || about.length > 300) {
  stop("--about is one sentence of at most 300 letters, without quotes or < >.");
}
if (values.package && (!values.folder || values.host || values.port)) {
  stop("--package needs --folder, and Remote chooses the host and port.");
}
if (!values.package && !/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(values.host)) {
  stop("--host is the hostname of this Remote server, such as remote.example.com. It is in the project instructions.");
}
if (!/^#[0-9a-f]{6}$/i.test(values.color)) {
  stop("--color looks like #2453ea.");
}
if (!/^[a-z0-9]+(-[a-z0-9]+)*$/.test(values.icon)) {
  stop("--icon is a name from lucide.dev/icons, such as chef-hat.");
}
const folder = path.resolve(values.folder ?? path.join("/workspace", slug));
if (existsSync(folder) && (await readdir(folder)).length) {
  stop(`${folder} already has files in it. Choose another name or --folder.`);
}

const isFree = (port) => new Promise((resolve) => {
  const server = createServer().once("error", () => resolve(false));
  server.listen(port, "0.0.0.0", () => server.close(() => resolve(true)));
});
// Ports other apps were given, also when they are not running now.
async function takenPorts() {
  const units = existsSync("/etc/systemd/system") ? (await readdir("/etc/systemd/system")).map((file) => Number(file.match(/-app-(\d+)\.service$/)?.[1])) : [];
  const apps = existsSync("/workspace") ? (await readdir("/workspace", { withFileTypes: true })).filter((entry) => entry.isDirectory()).map(({ name: other }) => path.join("/workspace", other, "app.json")).filter(existsSync) : [];
  const ports = await Promise.all(apps.map(async (file) => JSON.parse(await readFile(file, "utf8")).port).map((port) => port.catch(() => null)));
  return new Set([...units, ...ports].filter(Boolean));
}
let port = Number(values.port);
if (values.package) {
  port = 3100; // Only for local checks. Remote sets PORT when it runs the app.
} else if (values.port) {
  if (!Number.isInteger(port) || port < 1024 || port > 65535 || !(await isFree(port))) {
    stop(`Port ${values.port} is not free or not between 1024 and 65535.`);
  }
} else {
  const taken = await takenPorts();
  for (port = 3100; taken.has(port) || !(await isFree(port)); port += 1);
}

const run = (command, args, options = {}) => execFileSync(command, args, { cwd: folder, stdio: "inherit", ...options });
const step = (text) => console.log(`\n${text}`);

step(`Making ${name} in ${folder}`);
await mkdir(path.dirname(folder), { recursive: true });
await cp(template, folder, { recursive: true, filter: (file) => !/\/(node_modules|dist|bin|\.data|\.cache)(\/|$)/.test(file.slice(template.length)) });
await rename(path.join(folder, "gitignore"), path.join(folder, ".gitignore"));
await mkdir(path.join(folder, ".data"), { mode: 0o700 });
await mkdir(path.join(folder, "bin"));
await chmod(path.join(folder, "app"), 0o755);

const appFile = path.join(folder, "app.json");
const app = JSON.parse(await readFile(appFile, "utf8"));
const { timeZone } = Intl.DateTimeFormat().resolvedOptions();
Object.assign(app, { name, slug, description: about, color: values.color.toLowerCase(), icon: values.icon, port, host: values.host, timeZone, frameAncestors: values.package ? [] : [`https://${values.host}`, `https://*.${values.host}`], ...(values.package ? { package: true } : {}) });
await writeFile(appFile, `${JSON.stringify(app, null, 2)}\n`);
const words = { __NAME__: name, __DESCRIPTION__: about, __PORT__: port, __HOST__: values.host, __HOST_NAME__: os.hostname().split(".")[0] };
const packaged = {
  "README.md": "> This is the FutrX app of a Remote application. Remote installs, runs, updates and stops it, and gives it its address. Where this text mentions installing, restarting or a fixed address, Remote does that.\n",
  "AGENTS.md": "> **Packaged app.** Remote runs this app as part of a Remote application, so `./app ship` checks, tests and builds without starting anything, and `install`, `restart`, `status` and `logs` do not apply. Try it with the preview command of the application's repository. Commit in that repository. Data is in `APP_DATA`, outside this folder.\n"
};
for (const file of ["README.md", "AGENTS.md"]) {
  const text = await readFile(path.join(folder, file), "utf8");
  const filled = text.replace(/__[A-Z_]+?__/g, (word) => words[word] ?? word);
  await writeFile(path.join(folder, file), values.package ? `${packaged[file]}\n${filled}` : filled);
}
await writeFile(path.join(folder, "CLAUDE.md"), "@AGENTS.md\n");
if (values.package) {
  await writeFile(path.join(folder, "go.mod"), "// Keeps this app's Go code out of the Remote application's own build. The app's module is in backend/.\nmodule futrx-app\n\ngo 1.25\n");
}

try {
  step("Getting packages");
  run("npm", [existsSync(path.join(folder, "frontend", "package-lock.json")) ? "ci" : "install", "--no-audit", "--no-fund", "--loglevel=error"], { cwd: path.join(folder, "frontend") });
  for (const item of list(values.modules)) {
    const [module, icon] = item.split(":");
    run("./app", ["new-module", module, ...(icon ? ["--icon", icon] : [])]);
  }
  step("Making icons and colors");
  try {
    run("./app", ["brand"]);
  } catch (error) {
    // Remote shows a default icon for a name it does not know. So does the app.
    if (!values.package || app.icon === "sparkles") {
      throw error;
    }
    console.log(`Using the icon sparkles, because ${app.icon} is not a name from lucide.dev/icons. Change it in app.json and run ./app brand.`);
    app.icon = "sparkles";
    await writeFile(appFile, `${JSON.stringify(app, null, 2)}\n`);
    run("./app", ["brand"]);
  }
  if (!values.package) {
    run("git", ["init", "--quiet", "--initial-branch=main"]);
    run("git", ["config", "core.hooksPath", "guardrails/hooks"]);
  }
  step("Checking, testing and building");
  if (values["no-start"] && !values.package) {
    run("bash", ["-c", "./app check && ./app test && ./app build"]);
  } else {
    run("./app", ["ship"]);
  }
  if (!values.package) {
    run("git", ["add", "--all"]);
    // A neutral name, so nobody's address ends up in the history without being asked.
    run("git", ["-c", "user.name=FutrX", "-c", "user.email=app@localhost", "commit", "--quiet", "--no-verify", "-m", `Start ${name}`]);
  }
} catch (error) {
  if (values.package) {
    stop(`\nThis stopped before it was finished: ${error.message}\nFix the problem and run the same command again.`);
  }
  stop(`\nThis stopped before it was finished: ${error.message}\nThe files are in ${folder}. Fix the problem there and run ./app ship, or remove the folder and start again.`);
}
step(values.package ? `${name} is ready.` : `${name} is ready. Next: read ${path.join(folder, "AGENTS.md")}`);
