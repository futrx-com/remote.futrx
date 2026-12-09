// Reports layer-rule violations in one place:
//   - import rules (which layer may import which) from ESLint, eslint.config.js
//   - the rest (folders, .tsx-only ui/, use* hooks, stateless services, where
//     browser storage and contexts live) from guardrails/architecture/layerRules.ts
//
//   npm run check:architecture                      summary; fails on new violations
//   npm run check:architecture -- --all             also list every remaining violation
//   npm run check:architecture -- --all --module chat   only that module (or app, core)
//   npm run check:architecture -- --prune           drop fixed entries from both baselines
//
// --prune only ever removes entries. New violations cannot be added to the
// baseline from here; fix them instead.
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, relative } from "node:path";
import {
  BASELINE_PATH,
  compareWithBaseline,
  layoutProblems,
  readBaseline,
} from "../guardrails/architecture/layerRules.ts";
import { checkModuleNames } from "../guardrails/architecture/moduleNames.ts";
import { checkStoreArchitecture } from "../guardrails/architecture/storeArchitecture.ts";

const args = process.argv.slice(2);
const listAll = args.includes("--all");
const prune = args.includes("--prune");
const moduleIndex = args.indexOf("--module");
const onlyModule = moduleIndex >= 0 ? args[moduleIndex + 1] : null;

const color = process.stdout.isTTY
  ? {
      red: (s: string) => `\x1b[31m${s}\x1b[0m`,
      green: (s: string) => `\x1b[32m${s}\x1b[0m`,
      dim: (s: string) => `\x1b[2m${s}\x1b[0m`,
      bold: (s: string) => `\x1b[1m${s}\x1b[0m`,
    }
  : {
      red: (s: string) => s,
      green: (s: string) => s,
      dim: (s: string) => s,
      bold: (s: string) => s,
    };

/** "modules/chat/ui/X.tsx: rule (target)" → file and the rest. */
function split(entry: string): { file: string; rule: string } {
  const at = entry.indexOf(": ");
  return { file: entry.slice(0, at), rule: entry.slice(at + 2) };
}

function ownerOf(file: string): string {
  const parts = file.split("/");
  return parts[0] === "modules" ? parts[1] : parts[0];
}

function printByFile(entries: string[], mark: string): void {
  const byFile = new Map<string, string[]>();
  for (const entry of entries) {
    const { file, rule } = split(entry);
    byFile.set(file, [...(byFile.get(file) ?? []), rule]);
  }
  for (const [file, rules] of [...byFile].sort()) {
    console.log(`  ${color.bold(file)}`);
    for (const rule of rules) console.log(`    ${mark} ${rule}`);
  }
}

// ── Import rules: ESLint ────────────────────────────────────────────────
interface EslintResult {
  filePath: string;
  messages: { ruleId: string | null; message: string; line: number }[];
}
const eslintArgs = [
  "src",
  "--format",
  "json",
  ...(prune ? ["--prune-suppressions"] : []),
];
let eslintOutput = "";
try {
  eslintOutput = execFileSync("node_modules/.bin/eslint", eslintArgs, {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  });
} catch (error) {
  eslintOutput = (error as { stdout?: string }).stdout ?? "";
  if (!eslintOutput.trim().startsWith("[")) {
    // ESLint refused to run: usually suppressions for violations that are gone.
    console.log(
      color.red(
        "\n✗ eslint: " + ((error as { stderr?: string }).stderr ?? "").trim(),
      ),
    );
    console.log(
      color.dim(
        "  Run `npm run check:architecture -- --prune` to update eslint-suppressions.json.",
      ),
    );
    eslintOutput = "[]";
    process.exitCode = 1;
  }
}
const eslintNew = (JSON.parse(eslintOutput) as EslintResult[])
  .flatMap((result) =>
    result.messages.map((message) => ({
      ...message,
      file: relative("src", result.filePath),
    })),
  )
  .filter((message) => message.ruleId === "boundaries/dependencies");
const suppressions = JSON.parse(
  readFileSync("eslint-suppressions.json", "utf8"),
) as Record<string, Record<string, { count: number }>>;
const suppressedByOwner = new Map<string, number>();
let suppressed = 0;
for (const [file, rules] of Object.entries(suppressions)) {
  const count = rules["boundaries/dependencies"]?.count ?? 0;
  const owner = ownerOf(file.replace(/^src\//, ""));
  if (onlyModule && owner !== onlyModule) continue;
  suppressed += count;
  suppressedByOwner.set(owner, (suppressedByOwner.get(owner) ?? 0) + count);
}

const layout = await layoutProblems();
let { added, fixed, remaining } = await compareWithBaseline();
let failed = false;

if (eslintNew.length > 0) {
  failed = true;
  console.log(color.red(`\n✗ ${eslintNew.length} new import violation(s)`));
  printByFile(
    eslintNew.map(
      (message) => `${message.file}: line ${message.line}: ${message.message}`,
    ),
    color.red("✗"),
  );
  console.log(
    color.dim(
      "  ui/ reaches services and state through hooks/; hooks/ reach transport through services/.",
    ),
  );
}

if (layout.length > 0) {
  failed = true;
  console.log(color.red(`\n✗ ${layout.length} module layout problem(s)`));
  for (const problem of layout) console.log(`    ${problem}`);
  console.log(
    color.dim("  Run `npm run new-module -- --all` to add missing layers."),
  );
}

if (added.length > 0) {
  failed = true;
  console.log(color.red(`\n✗ ${added.length} new violation(s)`));
  printByFile(added, color.red("✗"));
  console.log(
    color.dim(
      "  ui/ reaches services and state through hooks/; hooks/ reach transport through services/.",
    ),
  );
}

if (fixed.length > 0) {
  if (prune) {
    const keep = new Set(fixed);
    const next = readBaseline().filter((entry) => !keep.has(entry));
    writeFileSync(BASELINE_PATH, `${JSON.stringify(next, null, 2)}\n`);
    console.log(
      color.green(
        `\n✓ removed ${fixed.length} fixed violation(s) from ${relative(process.cwd(), BASELINE_PATH)}`,
      ),
    );
    printByFile(fixed, color.green("✓"));
    fixed = [];
  } else {
    failed = true;
    console.log(
      color.red(
        `\n✗ ${fixed.length} fixed violation(s) still listed in the baseline`,
      ),
    );
    printByFile(fixed, color.green("✓"));
    console.log(
      color.dim(
        "  Run `npm run check:architecture -- --prune` to remove them.",
      ),
    );
  }
}

if (onlyModule)
  remaining = remaining.filter(
    (entry) => ownerOf(split(entry).file) === onlyModule,
  );

const byRule = new Map<string, number>();
const byOwner = new Map<string, number>();
for (const entry of remaining) {
  const rule = split(entry).rule.replace(/ \(.*\)$/, "");
  byRule.set(rule, (byRule.get(rule) ?? 0) + 1);
  const owner = ownerOf(split(entry).file);
  byOwner.set(owner, (byOwner.get(owner) ?? 0) + 1);
}

const scope = onlyModule ? ` in ${onlyModule}` : "";
console.log(
  `\n${suppressed} known import violation(s)${scope} still to fix (eslint-suppressions.json)`,
);
if (!onlyModule && suppressedByOwner.size > 0) {
  console.log(
    color.dim(
      `  by area: ${[...suppressedByOwner]
        .sort((a, b) => b[1] - a[1])
        .map(([owner, count]) => `${owner} ${count}`)
        .join(", ")}`,
    ),
  );
}
if (listAll && suppressed > 0) {
  // Re-run ESLint against an empty suppressions file to see every known one.
  const empty = join(mkdtempSync(join(tmpdir(), "layers-")), "none.json");
  writeFileSync(empty, "{}");
  let all = "[]";
  try {
    all = execFileSync(
      "node_modules/.bin/eslint",
      [
        "src",
        "--format",
        "json",
        "--suppressions-location",
        empty,
        "--pass-on-unpruned-suppressions",
      ],
      { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] },
    );
  } catch (error) {
    all = (error as { stdout?: string }).stdout ?? "[]";
  }
  const known = (JSON.parse(all) as EslintResult[])
    .flatMap((result) =>
      result.messages.map((message) => ({
        ...message,
        file: relative("src", result.filePath),
      })),
    )
    .filter(
      (message) =>
        message.ruleId === "boundaries/dependencies" &&
        (!onlyModule || ownerOf(message.file) === onlyModule),
    )
    .map(
      (message) => `${message.file}: line ${message.line}: ${message.message}`,
    );
  console.log("");
  printByFile(known, "·");
}
console.log(
  `\n${remaining.length} other known violation(s)${scope} still to fix (guardrails/architecture/architecture-baseline.json)`,
);
for (const [rule, count] of [...byRule].sort((a, b) => b[1] - a[1])) {
  console.log(`  ${String(count).padStart(4)}  ${rule}`);
}
if (!onlyModule && byOwner.size > 0) {
  console.log(
    color.dim(
      `  by area: ${[...byOwner]
        .sort((a, b) => b[1] - a[1])
        .map(([owner, count]) => `${owner} ${count}`)
        .join(", ")}`,
    ),
  );
}

if (listAll && remaining.length > 0) {
  console.log("");
  printByFile(remaining, "·");
} else if (remaining.length > 0) {
  console.log(
    color.dim("  Add --all to list them, --module <name> to narrow."),
  );
}

for (const check of [checkModuleNames, checkStoreArchitecture]) {
  try {
    await check();
  } catch (error) {
    failed = true;
    console.log(
      color.red(
        `\n✗ ${error instanceof Error ? error.message : String(error)}`,
      ),
    );
  }
}

const ok = !failed && process.exitCode !== 1;
console.log(
  ok
    ? color.green("\n✓ no new violations")
    : color.red("\n✗ architecture check failed"),
);
process.exit(ok ? 0 : 1);
