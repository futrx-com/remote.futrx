// Checks that mobile and desktop build every screen out of the same nested
// components as web. Web is the reference. See UI/compareTrees.ts for the rules.
//
// Run it from frontend/:
//
//   npm run check:ui                              summary; fails on new differences
//   npm run check:ui -- --all                     also list the known differences
//   npm run check:ui -- --prune                   drop fixed entries from the baseline
//   npm run check:ui -- --tree                    print every screen's tree
//   npm run check:ui -- --tree chat --platform mobile   only screens whose name has "chat"
//   npm run check:ui -- --report out.json         also write every failure as JSON
//
// --prune only ever removes entries. New differences cannot be added to the
// baseline from here; make the platform match web instead.
import { writeFileSync } from "node:fs";
import { relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import {
  PLATFORMS,
  extractForest,
  printTree,
  type Platform,
} from "./UI/componentTree.ts";
import {
  REFERENCE,
  UI_BASELINE_PATH,
  compareWithUiBaseline,
  readUiBaseline,
  type TreeViolation,
} from "./UI/compareTrees.ts";

const args = process.argv.slice(2);
const listAll = args.includes("--all");
const prune = args.includes("--prune");
const valueOf = (flag: string): string | null => {
  const at = args.indexOf(flag);
  const value = at >= 0 ? args[at + 1] : undefined;
  return value && !value.startsWith("--") ? value : null;
};
const reportPath = valueOf("--report") ? resolve(valueOf("--report")!) : null;

process.chdir(fileURLToPath(new URL("../../../frontend/", import.meta.url)));

const color = process.stdout.isTTY
  ? {
      red: (s: string) => `\x1b[31m${s}\x1b[0m`,
      green: (s: string) => `\x1b[32m${s}\x1b[0m`,
      dim: (s: string) => `\x1b[2m${s}\x1b[0m`,
    }
  : { red: (s: string) => s, green: (s: string) => s, dim: (s: string) => s };

if (args.includes("--tree")) {
  const filter = valueOf("--tree");
  const only = valueOf("--platform") as Platform | null;
  if (only && !PLATFORMS.includes(only)) {
    console.error(`--platform must be one of ${PLATFORMS.join(", ")}`);
    process.exit(2);
  }
  for (const platform of only ? [only] : PLATFORMS) {
    console.log(color.green(`\n${platform}`));
    const forest = await extractForest(platform);
    for (const [name, node] of forest)
      if (!filter || name.includes(filter))
        console.log(printTree(node).join("\n"));
    if (forest.size === 0) console.log(color.dim("  no screens"));
  }
  process.exit(0);
}

const WHAT: Record<TreeViolation["kind"], (v: TreeViolation) => string> = {
  "missing-screen": (v) =>
    `${v.platform} has no ${v.component} screen, but ${REFERENCE} does`,
  "missing-component": (v) =>
    `${v.trail.join(" > ")} does not import ${v.component} on ${v.platform}, but does on ${REFERENCE}`,
  "extra-component": (v) =>
    `${v.trail.join(" > ")} imports ${v.component} on ${v.platform}, but not on ${REFERENCE}`,
  "empty-file": (v) =>
    `${v.component} is empty: it only imports or re-exports another file and renders nothing itself`,
};
const FIX: Record<TreeViolation["kind"], string> = {
  "missing-screen": `Add the screen under screens/<feature>/ui/<platform>/ with the components ${REFERENCE}'s screen uses.`,
  "missing-component": `Import and render the component's platform version from this file.`,
  "extra-component": `Remove the import, or add it to the ${REFERENCE} version so both nest it the same way.`,
  "empty-file": `Write the component out in this file instead of re-exporting another one, or delete the file.`,
};

const { added, fixed, remaining } = await compareWithUiBaseline();
let failed = false;

if (added.length > 0) {
  failed = true;
  console.log(
    color.red(
      `\n✗ ${added.length} component tree difference(s) from ${REFERENCE}`,
    ),
  );
  for (const violation of added)
    console.log(`  ${color.red("✗")} ${WHAT[violation.kind](violation)}`);
  console.log(
    color.dim(
      `  Compare with \`npm run check:ui -- --tree <screen> --platform ${REFERENCE}\`. ${REFERENCE} is the reference: the other platforms match it.`,
    ),
  );
}

if (fixed.length > 0) {
  if (prune) {
    const gone = new Set(fixed);
    const next = readUiBaseline().filter((entry) => !gone.has(entry));
    writeFileSync(UI_BASELINE_PATH, `${JSON.stringify(next, null, 2)}\n`);
    console.log(
      color.green(
        `\n✓ removed ${fixed.length} fixed difference(s) from ${relative(process.cwd(), UI_BASELINE_PATH)}`,
      ),
    );
    for (const entry of fixed) console.log(`  ${color.green("✓")} ${entry}`);
  } else {
    failed = true;
    console.log(
      color.red(
        `\n✗ ${fixed.length} fixed difference(s) still listed in the baseline`,
      ),
    );
    for (const entry of fixed) console.log(`  ${color.green("✓")} ${entry}`);
    console.log(
      color.dim("  Run `npm run check:ui -- --prune` to remove them."),
    );
  }
}

const byPlatform = new Map<string, number>();
for (const entry of remaining) {
  const platform = entry.slice(0, entry.indexOf(":"));
  byPlatform.set(platform, (byPlatform.get(platform) ?? 0) + 1);
}
console.log(
  `\n${remaining.length} known component tree difference(s) still to fix (${relative("..", UI_BASELINE_PATH)})`,
);
for (const [platform, count] of byPlatform)
  console.log(`  ${String(count).padStart(4)}  ${platform}`);
if (listAll) for (const entry of remaining) console.log(`  · ${entry}`);
else if (remaining.length > 0)
  console.log(color.dim("  Add --all to list them."));

if (reportPath) {
  const problems = added.map((violation) => ({
    file: `frontend/src/${violation.file}`,
    line: null,
    code: null,
    rule: `component tree: ${violation.entry}`,
    title: WHAT[violation.kind](violation),
    why: `${REFERENCE} is the reference for the component tree of every screen, so mobile and desktop must nest the same components.`,
    fix: FIX[violation.kind],
  }));
  writeFileSync(reportPath, `${JSON.stringify({ problems }, null, 2)}\n`);
}

console.log(
  failed
    ? color.red("\n✗ component tree check failed")
    : color.green("\n✓ no new component tree differences"),
);
process.exit(failed ? 1 : 0);
