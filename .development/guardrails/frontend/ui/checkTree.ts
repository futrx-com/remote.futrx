// Checks each platform's screens and components against the component tree in
// tree/ (screens.json, modules.json and core.json), which is written by hand.
// The format is described under "UI trees" in ../README.md.
//
// Run it from frontend/:
//
//   npm run check:ui                          every platform
//   npm run check:ui -- --platform web        one platform
//
// First it checks the tree itself: entries may specify `platforms` and
// `imports`. Component names are unique, every name in `imports` is a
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
// Omitting `platforms` means all three platforms. Desktop support is checked
// against both the Tauri connection screen and the web workspace it opens.
// Only component (.tsx) imports count in the tree. Dom, Ico
// and icons are not components: what they import counts as imported by the
// component that uses them.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { boundaryPath, renderPlatforms } from "./renderPlatforms.ts";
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
const DESKTOP_ENTRY_POINTS = [
  ["main.desktop.tsx", "desktop"],
  ["main.web.tsx", "web"],
] as const;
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
  platforms: Platform[];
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
const belongs = (entry: Entry, platform: Platform) =>
  entry.platforms.includes(platform);
const only = (entry: Entry) => `${entry.platforms.join(" and ")} only`;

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

/** Excludes type-only imports and re-exports. */
function importsValue(node: ts.Node): boolean {
  if (ts.isExportDeclaration(node)) {
    if (node.isTypeOnly) return false;
    const clause = node.exportClause;
    return (
      !clause ||
      !ts.isNamedExports(clause) ||
      clause.elements.some((element) => !element.isTypeOnly)
    );
  }
  if (!ts.isImportDeclaration(node)) return true;
  const clause = node.importClause;
  if (!clause) return true;
  if (clause.isTypeOnly) return false;
  if (clause.name) return true;
  const bindings = clause.namedBindings;
  if (!bindings || ts.isNamespaceImport(bindings)) return true;
  return bindings.elements.some((element) => !element.isTypeOnly);
}

const rendering = new Map<string, Map<string, Set<Platform>>>();
/** Runtime imports resolved in the build that uses the file. */
function importedFiles(
  file: Source,
  paths: Set<string>,
  platform: Platform,
  runtime: Platform,
): string[] {
  const found = new Set<string>();
  for (const { specifier, node, inlineType } of allImports(file.module)) {
    if (inlineType || !importsValue(node)) continue;
    const target = resolveImport(paths, file.path, specifier, platform)?.target;
    if (!target || target === file.path || target === boundaryPath) continue;
    const allowed = rendering.get(file.path)?.get(specifier);
    if (allowed && !allowed.has(runtime)) continue;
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
        const { platforms = DEFAULT_PLATFORMS } = raw;
        if (
          !Array.isArray(platforms) ||
          platforms.length === 0 ||
          platforms.some((p) => !PLATFORMS.includes(p)) ||
          new Set(platforms).size !== platforms.length
        ) {
          problems.push(
            `${label}: "platforms" must list some of ${PLATFORMS.join(", ")}, each once`,
          );
          continue;
        }
        if (
          raw.platforms !== undefined &&
          platforms.length === PLATFORMS.length
        )
          problems.push(
            `${label}: omit "platforms" when all platforms are supported`,
          );
        const entry: Entry = {
          id:
            file === "core"
              ? `core/${group}/${key}`
              : `${file}/${group}/ui/${key}`,
          name: key.split("/").pop()!,
          label,
          screen: file === "screens",
          imports: [...new Set(imports as string[])],
          platforms: platforms as Platform[],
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
  const desktopPaths = new Map<string, Platform>();
  const webPaths = new Set<string>();
  if (platforms.some((platform) => platform !== "mobile")) {
    for (const file of all) {
      if (!file.path.endsWith(".tsx") || platformOf(file.path) !== "web")
        continue;
      rendering.set(
        file.path,
        renderPlatforms(
          file.module,
          (specifier) =>
            resolveImport(paths, file.path, specifier, "web")?.target,
          (message) => {
            console.error(`src/${file.path}: ${message}`);
            failed = true;
          },
        ),
      );
    }
    function trace(root: string, build: Platform, runtime: Platform) {
      const visited = new Set<string>();
      function walk(path: string) {
        if (visited.has(path)) return;
        visited.add(path);
        if (runtime === "web") webPaths.add(path);
        else if (!desktopPaths.has(path)) desktopPaths.set(path, build);
        for (const child of importedFiles(
          byPath.get(path)!,
          paths,
          build,
          runtime,
        ))
          walk(child);
      }
      if (byPath.has(root)) walk(root);
      else {
        console.error(`src/${root}: entry point is missing`);
        failed = true;
      }
    }
    trace("main.web.tsx", "web", "web");
    for (const [root, build] of DESKTOP_ENTRY_POINTS)
      trace(root, build, "desktop");
  }
  const desktopOnly = (path: string) =>
    desktopPaths.has(path) && !webPaths.has(path);
  // Each id's file per platform; "shared" for a file with no platform.
  const filesOf = new Map<string, Map<Platform | "shared", string>>();
  for (const path of paths) {
    if (!path.endsWith(".tsx")) continue;
    const id = componentName(path);
    const files = filesOf.get(id) ?? new Map<Platform | "shared", string>();
    files.set(platformOf(path) ?? "shared", path);
    filesOf.set(id, files);
  }
  const fileFor = (id: string, platform: Platform) => {
    const files = filesOf.get(id);
    if (platform === "desktop") {
      return [
        files?.get("desktop"),
        files?.get("web"),
        files?.get("shared"),
      ].find((path) => path && desktopPaths.has(path));
    }
    const file = files?.get(platform) ?? files?.get("shared");
    if (platform === "web" && file && desktopOnly(file)) return undefined;
    return file;
  };

  /** The component ids `path` imports on `platform`, in import order. */
  const importsOf = (
    path: string,
    platform: Platform,
    runtime: Platform,
  ): string[] => {
    const found: string[] = [];
    const seen = new Set([path]);
    const walk = (from: string): void => {
      for (const child of importedFiles(
        byPath.get(from)!,
        paths,
        platform,
        runtime,
      )) {
        if (!child.endsWith(".tsx")) continue;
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

    if (platform === "desktop") {
      for (const entry of entries.values()) {
        if (!belongs(entry, platform) || fileFor(entry.id, platform)) continue;
        const path =
          filesOf.get(entry.id)?.get("desktop") ??
          filesOf.get(entry.id)?.get("web") ??
          expectedFile(entry.id, "desktop");
        at(
          path,
          `${entry.label} lists desktop, but the desktop app does not load it`,
        );
      }
    }

    if (platform === "web") {
      for (const entry of entries.values()) {
        const path = filesOf.get(entry.id)?.get("web");
        if (path && desktopOnly(path) && belongs(entry, "web"))
          at(path, `${entry.label} lists web but renders only on desktop`);
      }
    }
    // Screen files the tree does not give this platform.
    const listed = new Set(screens.map((entry) => entry.id));
    for (const path of [...paths].sort()) {
      if (!path.startsWith("screens/") || !path.endsWith(".tsx")) continue;
      if (platform === "web" && desktopOnly(path)) continue;
      const usedByDesktop = platform === "desktop" && desktopPaths.has(path);
      if (
        (!usedByDesktop && platformOf(path) !== platform) ||
        listed.has(componentName(path))
      )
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
      const file =
        filesOf.get(entry.id)?.get(platform) ??
        (platform === "desktop" ? fileFor(entry.id, platform) : undefined);
      if (file && !(platform === "web" && desktopOnly(file)))
        at(file, `${entry.label} is ${only(entry)}`);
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
      const file = fileFor(entry.id, platform);
      const build =
        (platform === "desktop" && file && desktopPaths.get(file)) || platform;
      // Another caller may render this child on both platforms. Respect
      // the boundary at this particular import when checking its parent.
      const excluded = new Set<string>();
      if (file && build === "web") {
        for (const [specifier, allowed] of rendering.get(file) ?? []) {
          const child = resolveImport(paths, file, specifier, build)?.target;
          if (child && !allowed.has(platform))
            excluded.add(componentName(child));
        }
      }
      const expected = entry.imports
        .map((name) => byName.get(name))
        .filter((target): target is Entry => !!target)
        .filter(
          (target) => belongs(target, platform) && !excluded.has(target.id),
        );
      if (!file && platform !== "desktop")
        at(
          expectedFile(entry.id, platform),
          `is missing; ${entry.label} needs it on ${platform}`,
        );
      else if (file) {
        const actual = importsOf(file, build, platform);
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
