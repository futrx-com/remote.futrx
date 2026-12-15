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
const MOBILE_SCREENS = join(MODULES, "..", "screens", "mobile");
const LAYERS = [
  "ui/web",
  "ui/mobile",
  "ui/desktop",
  "hooks",
  "services",
  "state",
  "transport/http",
  "transport/socket",
  "models",
  "constants",
  "tests/ui",
  "tests/hooks",
  "tests/services",
  "tests/state",
  "tests/transport",
];

function readme(name: string) {
  return `# ${name}

TODO: describe the feature this module owns.

## State

TODO: explain where state lives, who owns it, and what persists.

## Interfaces

TODO: link to the hooks, components, or APIs callers use. Link to relevant
user documentation under \`docs/\`.

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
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
  for (const parent of ["transport", "tests"])
    rmSync(join(base, parent, ".gitkeep"), { force: true });
  mkdirSync(MOBILE_SCREENS, { recursive: true });
  const screenPath = join(MOBILE_SCREENS, name + ".tsx");
  if (!existsSync(screenPath)) {
    const title = name.replace(
      /(^|-)([a-z0-9])/g,
      (_, separator, letter) =>
        `${separator ? " " : ""}${letter.toUpperCase()}`,
    );
    writeFileSync(
      screenPath,
      `import { ModuleScreen } from "../../../mobile/ModuleScreen";

export default function Screen() {
  return <ModuleScreen title="${title}" />;
}
`,
    );
  }
  const readmePath = join(base, "README.md");
  if (!existsSync(readmePath)) writeFileSync(readmePath, readme(name));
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
