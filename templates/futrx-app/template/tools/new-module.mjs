// Adds a working module: table, rules, addresses, screens, a Home card and tests.
//
//   ./app new-module notes
//   ./app new-module recipes --one recipe --icon chef-hat --title Recipes
//
// Afterwards change it into what you need. Everything it made is ordinary code in this app.
import { existsSync } from "node:fs";
import { readdir, readFile, rename, rm } from "node:fs/promises";
import path from "node:path";
import { parseArgs } from "node:util";

import { addAt, addIcon, changeJson, copyWith, iconName } from "./edit.mjs";

const root = path.resolve(import.meta.dirname, "..");
let values;
let positionals;
try {
  ({ values, positionals } = parseArgs({ allowPositionals: true, options: { one: { type: "string" }, icon: { type: "string", default: "list" }, title: { type: "string" }, "no-menu": { type: "boolean" } } }));
} catch (error) {
  stop(`${error.message.split(". ")[0]}. Use: ./app new-module notes [--one note] [--icon notebook] [--title Notes] [--no-menu]`);
}
const [name] = positionals;
const valid = /^[a-z][a-z0-9]*(-[a-z0-9]+)*$/;
// Names the app or its languages already use.
const TAKEN = ["app", "settings", "notifications", "reminders", "core", "home", "device", "healthz", "main", "internal", "vendor", "testdata", "types", "service", "storage", "transport", "tests", "module", "migrations", "schedule", "identity", "upkeep", "alive", "process", "backup", "jobs"];
const VAGUE = ["utils", "util", "helpers", "common", "misc", "data", "items", "things", "manager", "shared"];

function stop(message) {
  console.error(message);
  process.exit(1);
}

if (!name || !valid.test(name) || name.length > 30) {
  stop("Give the module a name in small letters, plural if it is a list: ./app new-module notes");
}
if (TAKEN.includes(name) || VAGUE.includes(name)) {
  stop(`"${name}" is ${TAKEN.includes(name) ? "already used by the app" : "too vague to find later"}. Pick a name that says what is in it.`);
}
const one = values.one ?? (/ies$/.test(name) ? name.replace(/ies$/, "y") : /(ss|sh|ch|x)es$/.test(name) ? name.replace(/es$/, "") : name.replace(/s$/, ""));
if (!valid.test(one) || one === name) {
  stop(`What is one of the ${name} called? Add it: ./app new-module ${name} --one <name>`);
}

const words = (text) => text.replaceAll("-", " ");
const pascal = (text) => text.split("-").map((part) => part.charAt(0).toUpperCase() + part.slice(1)).join("");
const camel = (text) => pascal(text).replace(/^./, (letter) => letter.toLowerCase());
const start = (text) => text.charAt(0).toUpperCase() + text.slice(1);
const title = values.title ?? start(words(name));
if (!/^[\p{L}\p{N}][\p{L}\p{N} '-]{0,29}$/u.test(title)) {
  stop("Use letters, numbers and spaces for the title, and at most 30 of them.");
}
const icon = iconName(values.icon);
const folder = name.replaceAll("-", "");

const backend = path.join(root, "backend", "internal", "modules", folder);
const frontend = path.join(root, "frontend", "src", "modules", name);
const screens = path.join(root, "frontend", "src", "screens");
if (existsSync(backend) || existsSync(frontend) || existsSync(path.join(screens, `${name}.tsx`)) || existsSync(path.join(screens, `${one}.tsx`))) {
  stop(`There already is a module or screen called ${name} or ${one}.`);
}
if (!existsSync(path.join(root, "frontend", "node_modules", "lucide-react", "dist", "esm", "icons", `${values.icon}.mjs`))) {
  stop(`lucide.dev/icons has no icon called "${values.icon}".`);
}

// Assign the tone once, so adding another module leaves existing icons unchanged.
const tones = ["primary", "teal", "violet", "amber", "rose", "emerald"];
const modules = await readdir(path.dirname(frontend), { withFileTypes: true });
const count = modules.filter((entry) => entry.isDirectory() && entry.name !== "notifications").length;

// Longer words come first, so a short one never replaces part of them.
const inMenu = !values["no-menu"];
const replacements = [
  ["ZzBack ", inMenu ? "" : 'backTo="/" '],
  ["ZZ Items", title], ["ZZ Item", start(words(one))], ["zz items", words(name)], ["zz item", words(one)],
  ["ZZ_ITEMS", name.replaceAll("-", "_").toUpperCase()], ["zz_items", name.replaceAll("-", "_")],
  ["zz-items", name], ["zz-item", one], ["ZzItems", pascal(name)], ["ZzItem", pascal(one)], ["zzItems", camel(name)], ["zzItem", camel(one)],
  ["zzitems", folder], ["ZzIcon", icon], ["ZzTone", tones[count % tones.length]]
];
await copyWith(path.join(import.meta.dirname, "module", "backend"), backend, replacements);
await copyWith(path.join(import.meta.dirname, "module", "frontend", "module"), frontend, replacements);
await copyWith(path.join(import.meta.dirname, "module", "frontend", "screens"), path.join(root, ".new-screens"), replacements);
await rename(path.join(root, ".new-screens", `${name}.tsx`), path.join(screens, `${name}.tsx`));
await rename(path.join(root, ".new-screens", `${one}.tsx`), path.join(screens, `${one}.tsx`));
await rm(path.join(root, ".new-screens"), { recursive: true });

const wiring = path.join(root, "backend", "cmd", "app", "modules.go");
await addAt(wiring, "imports", `"app/internal/modules/${folder}"`);
await addAt(wiring, "modules", `${folder}.Module(),`);
await addIcon(root, icon);
const registry = path.join(screens, "registry.ts");
await addAt(registry, "screens", [
  `{ path: "/${name}", title: "${title}", icon: icons.${icon}, ${inMenu ? "nav: true, " : ""}load: () => import("./${name}.tsx") },`,
  `{ path: "/${name}/:id", title: "${start(words(one))}", icon: icons.${icon}, load: () => import("./${one}.tsx") },`
]);
await addAt(path.join(screens, "home.tsx"), "home-imports", `import { ${pascal(name)}Card } from "#modules/${name}/ui/${name}-card.tsx";`);
await addAt(path.join(screens, "home.tsx"), "home-cards", `<${pascal(name)}Card />`);
await addAt(path.join(root, "guardrails", "sample-data.mjs"), "samples", `["/api/${name}", { title: "A ${words(one)} to look at", details: "Made for the browser check." }],`);
await changeJson(path.join(root, "app.json"), (app) => {
  if (inMenu && app.shortcuts.length < 4) {
    app.shortcuts.push({ name: title, url: `/${name}` });
  }
});
console.log(`Added ${title}${inMenu ? "" : ". It is not in the menu, so it is reached from Home"}. Next: ./app ship`);
