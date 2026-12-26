// Checks each platform's screens and components against the component tree in
// tree/ (screens.json, modules.json and core.json), which is written by hand.
// The format is described under "Component trees" in ../README.md.
//
// Run it from frontend/:
//
//   npm run check:ui                          every platform
//   npm run check:ui -- --platform web        one platform
//
// First it checks the tree itself: every entry has only `imports` and
// `platforms`, component names are unique, every name in `imports` is a
// component, and every component is imported by something.
//
// Then, for each platform:
//
//   - every screen the tree gives the platform has a file, and no other
//     screen file exists on the platform;
//   - every component those screens reach through `imports` has a file;
//   - each of those files imports exactly the components its entry lists for
//     the platform, in any order;
//   - a screen or component the tree gives only to other platforms has no
//     file on this one;
//   - no .tsx file of the platform is empty: one that only imports or
//     re-exports another file (`export { default } from "…"`) renders nothing
//     itself, so it must be written out or deleted.
//
// An entry without `platforms` belongs on every platform with its own UI: web
// and mobile. The desktop app shows the server's web UI, so it has only the
// entries that name it. Only component
// (.tsx) imports count; hooks, services and type-only imports do not. Dom, Ico
// and icons are not components: what they import counts as imported by the
// component that uses them.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import ts from "../architecture/typescript.ts";
import {
  PLATFORMS,
  allImports,
  platformOf,
  resolveImport,
  sources,
  type Platform,
  type Source,
} from "../architecture/layerRules.ts";

const TREE = fileURLToPath(new URL("./tree/", import.meta.url));
const FILES = ["screens", "modules", "core"] as const;
/** Checked when no --platform is given. */
const DEFAULT_PLATFORMS: Platform[] = ["web", "mobile", "desktop"];
/**
 * Not components: mobile's HTML-shaped primitives and the icon set. What one
 * imports counts as imported by the component that uses it.
 */
const SKIPPED = new Set(["core/ui/Dom", "core/ui/Ico", "core/ui/icons"]);

interface Entry {
  /** Path under src/ without platform or extension, as in core/ui/Modal. */
  id: string;
  /** How `imports` refers to it: the last part of its key. */
  name: string;
  /** Where it is in the tree, as in `core.json › ui › Modal`. */
  label: string;
  screen: boolean;
  imports: string[];
  platforms: Platform[] | null;
}

const color = process.stdout.isTTY
  ? {
      red: (s: string) => `\x1b[31m${s}\x1b[0m`,
      green: (s: string) => `\x1b[32m${s}\x1b[0m`,
      dim: (s: string) => `\x1b[2m${s}\x1b[0m`,
    }
  : { red: (s: string) => s, green: (s: string) => s, dim: (s: string) => s };

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);
// The desktop app bundles only what names it; the rest of its UI is web's.
const belongs = (entry: Entry, platform: Platform) =>
  entry.platforms?.includes(platform) ?? platform !== "desktop";
const only = (entry: Entry) => `${entry.platforms!.join(" and ")} only`;

/** True when a file declares nothing of its own: only imports and re-exports. */
function isEmpty(module: ts.SourceFile): boolean {
  return module.statements.every(
    (statement) =>
      ts.isImportDeclaration(statement) ||
      (ts.isExportDeclaration(statement) && !!statement.moduleSpecifier),
  );
}

/** `modules/chat/ui/web/Composer.tsx` and `Composer.web.tsx` → `modules/chat/ui/Composer`. */
function componentName(path: string): string {
  const segments = path.replace(/\.tsx?$/, "").split("/");
  const last = segments.length - 1;
  segments[last] = segments[last].replace(/\.(?:web|mobile|desktop)$/, "");
  const uiAt = segments.findIndex(
    (segment, index) =>
      segment === "ui" &&
      (index === 1 || index === 2) &&
      (segments[0] === "core" ||
        segments[0] === "modules" ||
        segments[0] === "screens"),
  );
  const platformAt = uiAt + 1;
  if (
    uiAt > 0 &&
    platformAt < last &&
    PLATFORMS.some((platform) => platform === segments[platformAt])
  )
    segments.splice(platformAt, 1);
  return segments.join("/");
}

/** False for `import type …` and for imports whose names are all `type` names. */
function importsValue(node: ts.Node): boolean {
  if (!ts.isImportDeclaration(node)) return true;
  const clause = node.importClause;
  if (!clause) return true;
  if (clause.isTypeOnly) return false;
  if (clause.name) return true;
  const bindings = clause.namedBindings;
  if (!bindings || ts.isNamespaceImport(bindings)) return true;
  return bindings.elements.some((element) => !element.isTypeOnly);
}

/** The .tsx files `file` imports on `platform`, resolved as its build does. */
function componentFiles(
  file: Source,
  paths: Set<string>,
  platform: Platform,
): string[] {
  const found = new Set<string>();
  for (const { specifier, node, inlineType } of allImports(file.module)) {
    if (inlineType || !importsValue(node)) continue;
    const target = resolveImport(paths, file.path, specifier, platform)?.target;
    if (!target || target === file.path || !target.endsWith(".tsx")) continue;
    // Another platform's file. The architecture check reports it.
    const owner = platformOf(target);
    if (owner && owner !== platform) continue;
    found.add(target);
  }
  return [...found];
}

/** Reads tree/ into entries by id, and reports what is wrong with it. */
function readTree(): {
  entries: Map<string, Entry>;
  byName: Map<string, Entry>;
  problems: string[];
} {
  const entries = new Map<string, Entry>();
  const byName = new Map<string, Entry>();
  const problems: string[] = [];
  for (const file of FILES) {
    let data: unknown;
    try {
      data = JSON.parse(readFileSync(`${TREE}${file}.json`, "utf8"));
    } catch (error) {
      problems.push(`${file}.json: ${(error as Error).message}`);
      continue;
    }
    if (!isObject(data)) {
      problems.push(`${file}.json: must be an object of groups`);
      continue;
    }
    for (const [group, list] of Object.entries(data)) {
      if (!isObject(list)) {
        problems.push(`${file}.json › ${group}: must be an object of entries`);
        continue;
      }
      for (const [key, raw] of Object.entries(list)) {
        const label = `${file}.json › ${group} › ${key}`;
        if (!isObject(raw)) {
          problems.push(`${label}: must be an object, as in {}`);
          continue;
        }
        for (const field of Object.keys(raw))
          if (field !== "imports" && field !== "platforms")
            problems.push(
              `${label}: unknown field "${field}"; an entry has only "imports" and "platforms"`,
            );
        const imports = raw.imports ?? [];
        if (
          !Array.isArray(imports) ||
          imports.some((name) => typeof name !== "string")
        ) {
          problems.push(`${label}: "imports" must be a list of names`);
          continue;
        }
        for (const name of new Set(
          imports.filter((name, at) => imports.indexOf(name) !== at),
        ))
          problems.push(`${label}: imports ${name} more than once`);
        const platforms = raw.platforms;
        if (
          platforms !== undefined &&
          (!Array.isArray(platforms) ||
            platforms.length === 0 ||
            platforms.some((p) => !PLATFORMS.includes(p)) ||
            new Set(platforms).size !== platforms.length)
        ) {
          problems.push(
            `${label}: "platforms" must list some of ${PLATFORMS.join(", ")}, each once`,
          );
          continue;
        }
        const entry: Entry = {
          id:
            file === "core"
              ? `core/${group}/${key}`
              : `${file}/${group}/ui/${key}`,
          name: key.split("/").pop()!,
          label,
          screen: file === "screens",
          imports: [...new Set(imports as string[])],
          platforms: (platforms as Platform[] | undefined) ?? null,
        };
        entries.set(entry.id, entry);
        if (entry.screen) continue;
        const other = byName.get(entry.name);
        if (other)
          problems.push(
            `${label}: ${other.label} is also named ${entry.name}; component names must be unique`,
          );
        else byName.set(entry.name, entry);
      }
    }
  }

  const imported = new Set<string>();
  for (const entry of entries.values())
    for (const name of entry.imports) {
      const target = byName.get(name);
      if (target) imported.add(target.id);
      else
        problems.push(
          `${entry.label}: imports ${name}, which is not in modules.json or core.json`,
        );
    }
  for (const entry of entries.values())
    if (!entry.screen && !imported.has(entry.id))
      problems.push(`${entry.label}: nothing imports it`);
  return { entries, byName, problems };
}

/** Where a missing file for `id` goes on `platform`, relative to src/. */
function expectedFile(id: string, platform: Platform): string {
  const segments = id.split("/");
  const uiAt = segments[0] === "core" ? 1 : 2;
  if (segments[uiAt] === "ui") {
    segments.splice(uiAt + 1, 0, platform);
    return `${segments.join("/")}.tsx`;
  }
  return `${id}.${platform}.tsx`;
}

const args = process.argv.slice(2);
const chosen = args.flatMap((arg, at) =>
  args[at - 1] === "--platform" ? arg.split(",") : [],
);
const unknown = chosen.filter((p) => !PLATFORMS.includes(p as Platform));
if (args.includes("--platform") && (chosen.length === 0 || unknown.length)) {
  console.error(`--platform must be one of ${PLATFORMS.join(", ")}`);
  process.exitCode = 2;
} else {
  const platforms = chosen.length
    ? [...new Set(chosen as Platform[])]
    : DEFAULT_PLATFORMS;
  const { entries, byName, problems: treeProblems } = readTree();
  let failed = treeProblems.length > 0;
  if (failed) {
    console.log(color.red(`\n✗ ${treeProblems.length} problem(s) in tree/`));
    for (const problem of treeProblems) console.log(`  ${problem}`);
  }

  const all = await sources();
  const byPath = new Map(all.map((file) => [file.path, file]));
  const paths = new Set(byPath.keys());
  // Each id's file per platform; "shared" for a file with no platform.
  const filesOf = new Map<string, Map<Platform | "shared", string>>();
  for (const path of paths) {
    if (!path.endsWith(".tsx")) continue;
    const id = componentName(path);
    const files = filesOf.get(id) ?? new Map<Platform | "shared", string>();
    files.set(platformOf(path) ?? "shared", path);
    filesOf.set(id, files);
  }
  const fileFor = (id: string, platform: Platform) =>
    filesOf.get(id)?.get(platform) ?? filesOf.get(id)?.get("shared") ?? null;

  /** The component ids `path` imports on `platform`, in import order. */
  const importsOf = (path: string, platform: Platform): string[] => {
    const found: string[] = [];
    const seen = new Set([path]);
    const walk = (from: string): void => {
      for (const child of componentFiles(byPath.get(from)!, paths, platform)) {
        const id = componentName(child);
        if (!SKIPPED.has(id)) {
          if (!found.includes(id)) found.push(id);
        } else if (!seen.has(child)) {
          seen.add(child);
          walk(child);
        }
      }
    };
    walk(path);
    return found;
  };

  for (const platform of platforms) {
    const problems: string[] = [];
    const at = (file: string, message: string) =>
      problems.push(`src/${file}: ${message}`);
    const screens = [...entries.values()].filter(
      (entry) => entry.screen && belongs(entry, platform),
    );

    // Screen files the tree does not give this platform.
    const listed = new Set(screens.map((entry) => entry.id));
    for (const path of [...paths].sort()) {
      if (!path.startsWith("screens/") || !path.endsWith(".tsx")) continue;
      if (platformOf(path) !== platform || listed.has(componentName(path)))
        continue;
      const entry = entries.get(componentName(path));
      at(
        path,
        entry
          ? `${entry.label} is ${only(entry)}`
          : "is a screen screens.json does not list",
      );
    }
    // Components the tree gives only to other platforms.
    for (const entry of entries.values()) {
      if (entry.screen || belongs(entry, platform)) continue;
      const own = filesOf.get(entry.id)?.get(platform);
      if (own) at(own, `${entry.label} is ${only(entry)}`);
    }
    // Files that render nothing of their own.
    for (const path of [...paths].sort()) {
      if (!path.endsWith(".tsx") || platformOf(path) !== platform) continue;
      if (isEmpty(byPath.get(path)!.module))
        at(
          path,
          "is empty: it only imports or re-exports another file and renders nothing itself. Write the component out, or delete the file",
        );
    }

    // Every screen, then everything it reaches through `imports`, once each.
    const visited = new Set<string>();
    const visit = (entry: Entry): void => {
      if (visited.has(entry.id)) return;
      visited.add(entry.id);
      const expected = entry.imports
        .map((name) => byName.get(name))
        .filter((target): target is Entry => !!target)
        .filter((target) => belongs(target, platform));
      const file = fileFor(entry.id, platform);
      if (!file)
        at(
          expectedFile(entry.id, platform),
          `is missing; ${entry.label} needs it on ${platform}`,
        );
      else {
        const actual = importsOf(file, platform);
        for (const target of expected)
          if (!actual.includes(target.id))
            at(
              file,
              `does not import ${target.name}, which ${entry.label} lists`,
            );
        const wanted = new Set(expected.map((target) => target.id));
        for (const id of actual) {
          if (wanted.has(id)) continue;
          const target = entries.get(id);
          at(
            file,
            !target
              ? `imports ${id}, which is not in the tree`
              : !belongs(target, platform)
                ? `imports ${target.name}, but ${target.label} is ${only(target)}`
                : `imports ${target.name}, which ${entry.label} does not list`,
          );
        }
      }
      expected.forEach(visit);
    };
    screens.forEach(visit);

    const components = visited.size - screens.length;
    if (problems.length === 0) {
      console.log(
        color.green(
          `\n✓ ${platform} matches the tree: ${screens.length} screens, ${components} components`,
        ),
      );
      continue;
    }
    failed = true;
    console.log(
      color.red(
        `\n✗ ${platform}: ${problems.length} difference(s) from the tree (${screens.length} screens, ${components} components checked)`,
      ),
    );
    for (const problem of problems) console.log(`  ${problem}`);
  }

  if (failed)
    console.log(
      color.dim(
        "\nChange the files to match the tree. Change the tree in tree/ only when the design changes.",
      ),
    );
  process.exitCode = failed ? 1 : 0;
}
