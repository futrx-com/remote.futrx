// Creates a frontend module with every layer, or fills in the missing layers
// of an existing one. Empty layers get a .gitkeep so the folder is tracked.
//
//   npm run new-module -- <name>     create or complete one module
//   npm run new-module -- --all      complete every existing module
import {
  existsSync,
  mkdirSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const MODULES = join(
  dirname(fileURLToPath(import.meta.url)),
  "..",
  "src",
  "modules",
);
const LAYERS = [
  "ui",
  "hooks",
  "services",
  "state/memory",
  "state/persistent",
  "transport/http",
  "transport/socket",
  "models",
  "constants",
  "utils",
  "tests/ui",
  "tests/hooks",
  "tests/services",
  "tests/state",
  "tests/transport",
  "tests/utils",
];

function readme(name: string) {
  return `# ${name}

TODO: one paragraph on what this module is responsible for.

Layer rules are in [the frontend README](../../README.md#inside-a-module).
`;
}

function router(name: string) {
  const id = name.replace(/-([a-z])/g, (_, letter) => letter.toUpperCase());
  return `import type { ModuleRouter } from "@/core/models/routes.ts";

/** What the ${name} module mounts in the app; add it to app/routes.ts. */
export const ${id}Router: ModuleRouter = {};
`;
}

function scaffold(name: string) {
  if (!/^[a-z][a-z0-9-]*$/.test(name))
    throw new Error(`invalid module name: ${name}`);
  const base = join(MODULES, name);
  for (const layer of LAYERS) {
    const dir = join(base, layer);
    mkdirSync(dir, { recursive: true });
    const keep = join(dir, ".gitkeep");
    const others = readdirSync(dir).filter((entry) => entry !== ".gitkeep");
    if (others.length === 0) writeFileSync(keep, "");
    else if (existsSync(keep)) rmSync(keep);
  }
  // A parent layer only needs .gitkeep when nothing below it is tracked.
  for (const parent of ["state", "transport", "tests"])
    rmSync(join(base, parent, ".gitkeep"), { force: true });
  const readmePath = join(base, "README.md");
  if (!existsSync(readmePath)) writeFileSync(readmePath, readme(name));
  const routerPath = join(base, "router.tsx");
  if (!existsSync(routerPath)) writeFileSync(routerPath, router(name));
}

const arg = process.argv[2];
if (!arg) {
  console.error("usage: npm run new-module -- <name> | --all");
  process.exit(1);
}
const names =
  arg === "--all"
    ? readdirSync(MODULES, { withFileTypes: true })
        .filter((entry) => entry.isDirectory())
        .map((entry) => entry.name)
    : [arg];
for (const name of names) scaffold(name);
console.log(`scaffolded ${names.join(", ")}`);
