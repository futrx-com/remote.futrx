// Reads the frontend's code and returns what breaks the rules in guardrails/README.md.
import { readFile, readdir, stat } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";
import { pathToFileURL } from "node:url";

import { checkStyles } from "./styles.mjs";

// What each layer may import. A module's own layers are written without a place in front.
const CORE = {
  transport: ["core/transport"],
  services: ["core/services"],
  platform: ["core/platform", "core/services", "core/transport"],
  state: ["core/state", "core/platform", "core/services", "core/transport"],
  hooks: ["core/hooks", "core/state", "core/platform", "core/services", "core/transport"],
  ui: ["core/ui", "core/hooks", "core/state", "core/platform", "core/services"],
  tests: ["core/"]
};
const MODULE = {
  transport: ["transport", "core/transport"],
  services: ["services", "core/services"],
  hooks: ["hooks", "services", "transport", "core/hooks", "core/state", "core/platform", "core/services"],
  ui: ["ui", "hooks", "services", "core/ui", "core/hooks", "core/state", "core/platform", "core/services"],
  tests: ["services", "transport", "hooks", "core/services"]
};

// Names that only make sense in some places.
const ONLY_IN = [
  { rule: "network", names: ["fetch", "XMLHttpRequest", "WebSocket", "EventSource"], places: ["core/transport/"], message: "Talk to the server through core/transport" },
  { rule: "browser", names: ["localStorage", "sessionStorage", "indexedDB", "caches", "navigator", "Notification", "speechSynthesis"], places: ["core/platform/", "core/state/"], message: "Use what core/platform or core/state offers, or add it there" },
  { rule: "timers", names: ["setInterval"], places: ["core/state/"], message: "Data refreshes by itself. For anything on a clock, register a job in the backend" },
  { rule: "messages", names: ["alert", "confirm", "prompt"], places: [], message: "Use toast() or ask() from core/state/messages.ts" }
];
const FOLDERS = ["core", "modules", "screens"];

export async function checkFrontend(root, rules) {
  const frontend = path.join(root, "frontend");
  const src = path.join(frontend, "src");
  const parse = await parser(frontend);
  const findings = [];
  const report = (rule, file, line, message) => findings.push({ rule, file: `frontend/${file}`, line, message });
  const names = (await readdir(src, { recursive: true, withFileTypes: true })).filter((entry) => entry.isFile()).map((entry) => path.relative(src, path.join(entry.parentPath, entry.name)));
  const files = new Map();
  for (const name of names) {
    const text = await readFile(path.join(src, name), "utf8");
    if (/\.tsx?$/.test(name)) {
      const read = readCode(text, parse, name);
      files.set(name, read);
      checkCode(name, read, (rule, line, message) => report(rule, `src/${name}`, line, message));
    } else if (name.endsWith(".css")) {
      files.set(name, { imports: [] });
      checkStyles(name, text, (rule, line, message) => report(rule, `src/${name}`, line, message));
    }
    if (!/^[a-z0-9-]+(\.test)?\.(ts|tsx|css)$/.test(path.basename(name)) && path.basename(name) !== "README.md") {
      report("names", `src/${name}`, 1, "Name files in small letters with dashes, such as note-list.tsx");
    }
  }
  checkGraph(files, report);
  await checkModules(src, names, files, report);
  return findings;
}

async function parser(frontend) {
  const require = createRequire(path.join(frontend, "package.json"));
  const vite = createRequire(require.resolve("vite"));
  const { parseAst } = await import(pathToFileURL(vite.resolve("rolldown/parseAst")).href);
  return parseAst;
}

function readCode(text, parse, name) {
  const lines = [0];
  for (let at = text.indexOf("\n"); at >= 0; at = text.indexOf("\n", at + 1)) {
    lines.push(at + 1);
  }
  const lineOf = (offset) => lines.findLastIndex((start) => start <= offset) + 1;
  const found = { imports: [], uses: [], elements: [], strings: [], any: [], declared: new Set(), ownDefault: false };
  walk(parse(text, { lang: name.endsWith("x") ? "tsx" : "ts" }), (node, parent, key) => {
    const line = lineOf(node.start ?? 0);
    if (["ImportDeclaration", "ExportNamedDeclaration", "ExportAllDeclaration", "ImportExpression"].includes(node.type) && node.source?.value) {
      const typeOnly = node.importKind === "type" || node.exportKind === "type" || (node.specifiers?.length > 0 && node.specifiers.every((item) => item.importKind === "type"));
      found.imports.push({ from: node.source.value, line, typeOnly, later: node.type === "ImportExpression" });
    }
    if (node.type === "ExportDefaultDeclaration") {
      found.ownDefault = true;
    } else if (node.type === "TSAnyKeyword") {
      found.any.push(line);
    } else if (node.type === "Literal" && typeof node.value === "string") {
      found.strings.push({ value: node.value, line });
    } else if (node.type === "JSXOpeningElement" && node.name.type === "JSXIdentifier") {
      found.elements.push({ name: node.name.name, attributes: new Map(node.attributes.map((item) => [item.name?.name ?? "...", item.value])), line });
    } else if (node.type === "Identifier") {
      const isName = (parent?.type === "MemberExpression" && key === "property" && !parent.computed) || (parent?.type === "Property" && key === "key" && !parent.shorthand) || /^TS/.test(parent?.type ?? "") || (parent?.type === "MethodDefinition" && key === "key");
      const onWindow = parent?.type === "MemberExpression" && key === "property" && ["window", "globalThis", "self"].includes(parent.object.name);
      if (!isName || onWindow) {
        found.uses.push({ name: node.name, line });
      }
      if ((["VariableDeclarator", "FunctionDeclaration"].includes(parent?.type) && key === "id") || /^Import.*Specifier$/.test(parent?.type ?? "") || (/Function/.test(parent?.type ?? "") && key === "params") || (parent?.type === "Property" && key === "value")) {
        found.declared.add(node.name);
      }
    }
  });
  return found;
}

function walk(node, visit, parent, key) {
  if (Array.isArray(node)) {
    node.forEach((item) => walk(item, visit, parent, key));
  } else if (node && typeof node.type === "string") {
    visit(node, parent, key);
    for (const [name, value] of Object.entries(node)) {
      if (value && typeof value === "object") {
        walk(value, visit, node, name);
      }
    }
  }
}

// "#core/ui/card.tsx" and "./card.tsx" both become "core/ui/card.tsx". A package stays null.
function target(from, name) {
  if (from.startsWith("#")) {
    return from.slice(1);
  }
  return from.startsWith(".") ? path.join(path.dirname(name), from) : null;
}

function checkCode(name, { imports, uses, elements, strings, any, declared }, report) {
  const [place, first, second] = name.split("/");
  const layers = place === "core" ? CORE[first] : place === "modules" ? MODULE[second] : null;
  if (FOLDERS.includes(place) && place !== "screens" && !layers) {
    report("layers", 1, `The folders here are ${Object.keys(place === "core" ? CORE : MODULE).join(", ")}`);
  }
  for (const { from, line, typeOnly } of imports) {
    if (from === "lucide-react" && name !== "core/ui/icon-list.ts") {
      report("icons", line, "Add the icon to core/ui/icon-list.ts and use icons from core/ui/icons.ts");
    }
    const to = target(from, name);
    if (!to) {
      if (["preact", "preact/hooks", "preact/compat"].includes(from)) {
        report("react", line, 'Import from "react", so the code runs on both');
      }
      continue;
    }
    if (from.startsWith("..") && ["core", "modules"].includes(place)) {
      report("layers", line, "Write the full path, such as #core/ui/card.tsx");
    }
    const [toPlace, toFirst] = to.split("/");
    if (place === "core" && toPlace !== "core") {
      report("layers", line, "core must not know modules or screens");
    } else if (place === "modules" && toPlace === "modules" && toFirst !== first) {
      report("layers", line, "Modules don't use each other. Combine them in a screen");
    } else if (place === "modules" && !["core", "modules"].includes(toPlace)) {
      report("layers", line, "A module must not know the screens. Pass what it needs from the screen");
    } else if (layers && !typeOnly) {
      const inModule = place === "modules" && toPlace === "modules";
      const path = inModule ? to.split("/").slice(2).join("/") : to;
      if (!layers.some((allowed) => path.startsWith(allowed.endsWith("/") ? allowed : `${allowed}/`))) {
        report("layers", line, `${place === "core" ? first : second} must not import ${path.split("/").slice(0, inModule ? 1 : 2).join("/")}. The way is ui, hooks, services and transport`);
      }
    }
  }
  for (const { rule, names, places, message } of ONLY_IN) {
    const wrong = places.some((allowed) => name.startsWith(allowed)) || name === "main.tsx" ? null : uses.find((use) => names.includes(use.name) && !declared.has(use.name));
    if (wrong && !name.includes(".worker.") && !name.startsWith("core/tests/")) {
      report(rule, wrong.line, `${wrong.name}: ${message}`);
    }
  }
  any.forEach((line) => report("types", line, "Say what it is instead of any, or use unknown"));
  for (const { value, line } of strings) {
    if (/^#([0-9a-f]{3}|[0-9a-f]{6})$/i.test(value) || /^(rgb|hsl|oklch)a?\(/.test(value)) {
      report("colors", line, `${value}: use a color from brand.css, such as var(--accent)`);
    }
  }
  for (const { name: element, attributes, line } of elements) {
    if (attributes.has("dangerouslySetInnerHTML")) {
      report("html", line, "Text from people or the internet could run as code this way. Build it from elements");
    }
    if (element === "img" && !attributes.has("alt")) {
      report("access", line, 'Describe the picture with alt, or alt="" if it only decorates');
    }
    if (element === "button" && !attributes.has("type")) {
      report("access", line, 'Give the button type="button", or it sends the form around it');
    }
    if (["div", "span", "p", "li", "img", "section"].includes(element) && attributes.has("onClick")) {
      report("access", line, `A ${element} can't be reached with a keyboard. Use a button or a Link`);
    }
  }
}

function checkGraph(files, report) {
  const next = new Map([...files].map(([name, { imports }]) => [name, imports.filter(({ typeOnly }) => !typeOnly).map(({ from, later }) => ({ to: target(from, name), later })).filter(({ to }) => files.has(to))]));
  const done = new Set();
  const visit = (name, trail) => {
    if (trail.includes(name)) {
      report("cycles", `src/${name}`, 1, `These need each other: ${[...trail.slice(trail.indexOf(name)), name].join(" → ")}`);
      return;
    }
    if (!done.has(name)) {
      next.get(name).filter(({ later }) => !later).forEach(({ to }) => visit(to, [...trail, name]));
      done.add(name);
    }
  };
  files.forEach((_, name) => visit(name, []));

  const used = new Set();
  const reach = (name) => {
    if (!used.has(name)) {
      used.add(name);
      (files.get(name)?.imports ?? []).map(({ from }) => target(from, name)).filter((to) => files.has(to)).forEach(reach);
    }
  };
  reach("main.tsx");
  // Building blocks and device features may wait for their first use.
  [...files.keys()].filter((name) => /^core\/(platform|ui|hooks)\//.test(name)).forEach(reach);
  for (const [name] of files) {
    if (!used.has(name) && !/\.test\.ts$|\.worker\.ts$|\.d\.ts$/.test(name)) {
      report("unused", `src/${name}`, 1, "Nothing uses this file. Connect it or delete it");
    }
  }
}

async function checkModules(src, names, files, report) {
  const modules = await readdir(path.join(src, "modules"), { withFileTypes: true });
  for (const { name } of modules.filter((entry) => entry.isDirectory())) {
    const own = names.filter((file) => file.startsWith(`modules/${name}/`));
    if (!own.includes(`modules/${name}/README.md`)) {
      report("modules", `src/modules/${name}`, 1, "Say what this module does, in README.md");
    }
    if (!own.some((file) => file.startsWith(`modules/${name}/tests/`) && file.endsWith(".test.ts"))) {
      report("modules", `src/modules/${name}`, 1, "Add tests in tests/");
    }
  }
  const registry = await readFile(path.join(src, "screens", "registry.ts"), "utf8");
  for (const [name, { ownDefault }] of files) {
    if (name.startsWith("screens/") && name.endsWith(".tsx") && !(ownDefault && registry.includes(`"./${path.basename(name)}"`))) {
      report("screens", `src/${name}`, 1, "Only screens belong here. Each exports one by default and is in registry.ts");
    }
  }
  await stat(path.join(src, "main.tsx"));
}
