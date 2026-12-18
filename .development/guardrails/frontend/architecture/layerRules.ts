// Every module has the same layers (see npm run new-module):
//
//   ui/                 markup and the component's own lifecycle effects
//   hooks/              connects ui/ to state and coordinates work through services
//   services/           stateless logic, including formatting and business rules
//   state/              contexts, stores, providers, and browser storage
//   transport/          how services reach the backend (http/, socket/)
//   models/             types and interfaces used only by this module
//   constants/          every constant of this module
//   tests/              all tests, mirroring the folders above
//
// In a module, ui/ has web/, mobile/ and desktop/ folders, and every other layer
// is flat: its files sit directly in it. In core/, each layer has those three
// platform folders, and state/ is split by kind (memory/, persistent/) first.
//
// A file named *.web.*, *.mobile.* or *.desktop.* belongs to that platform; one
// with no platform suffix is shared. In every layer, code imports its own
// platform's files and shared ones; shared code imports shared ones only.
//
// Existing violations are frozen in architecture-baseline.json. A new violation
// fails, and so does a baseline entry that no longer happens, so the list can
// only shrink.
import { existsSync, readFileSync } from "node:fs";
import { readdir, readFile } from "node:fs/promises";
import { basename, join, posix, relative } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "./typescript.ts";

export const SOURCE_ROOT = fileURLToPath(
  new URL("../../../../frontend/src/", import.meta.url),
);
export const BASELINE_PATH = fileURLToPath(
  new URL("./architecture-baseline.json", import.meta.url),
);
const PLATFORMS = ["web", "mobile", "desktop"] as const;
const FLAT_LAYERS = [
  "constants",
  "hooks",
  "models",
  "services",
  "state",
  "transport",
  "tests",
];
const REQUIRED_LAYERS = [
  ...PLATFORMS.map((platform) => `ui/${platform}`),
  ...FLAT_LAYERS,
];
const ALLOWED_TOP_LEVEL = new Set([
  "ui",
  "hooks",
  "services",
  "state",
  "transport",
  "models",
  "constants",
  "tests",
  "README.md",
]);
const BROWSER_STORAGE = new Set([
  "localStorage",
  "sessionStorage",
  "indexedDB",
]);

interface Source {
  path: string;
  segments: string[];
  module: ts.SourceFile;
}

interface Import {
  specifier: string;
  typeOnly: boolean;
  node: ts.Statement;
}

/** Missing or unexpected folders in a module. */
export async function layoutProblems(): Promise<string[]> {
  const problems: string[] = [];
  for (const name of await moduleNames()) {
    const base = join(SOURCE_ROOT, "modules", name);
    for (const layer of REQUIRED_LAYERS) {
      if (!existsSync(join(base, layer)))
        problems.push(`modules/${name}/${layer} is missing`);
    }
    if (!existsSync(join(base, "README.md")))
      problems.push(`modules/${name}/README.md is missing`);
    for (const entry of await readdir(base)) {
      if (!ALLOWED_TOP_LEVEL.has(entry))
        problems.push(`modules/${name}/${entry} is not a layer`);
    }
    for (const layer of FLAT_LAYERS) {
      if (!existsSync(join(base, layer))) continue;
      for (const entry of await readdir(join(base, layer), {
        withFileTypes: true,
      })) {
        if (entry.isDirectory())
          problems.push(
            `modules/${name}/${layer}/${entry.name} breaks the flat layer`,
          );
      }
    }
    if (existsSync(join(base, "ui", "web", "pages")))
      problems.push(
        `modules/${name}/ui/web/pages belongs in src/screens/${name}/ui/web/`,
      );
    for (const screen of ["Screen.tsx", "Screen.mobile.tsx"]) {
      if (existsSync(join(base, "ui", "mobile", screen))) {
        problems.push(
          `modules/${name}/ui/mobile/${screen} belongs in src/screens/${name}/ui/mobile/`,
        );
      }
    }
  }
  return problems;
}

/** Violations that existed when the rules were introduced. */
export function readBaseline(): string[] {
  return JSON.parse(readFileSync(BASELINE_PATH, "utf8"));
}

/** Compares what the code does today with the frozen baseline. */
export async function compareWithBaseline(): Promise<{
  added: string[];
  fixed: string[];
  remaining: string[];
}> {
  const found = new Set(await violations());
  const baseline = new Set(readBaseline());
  return {
    added: [...found].filter((entry) => !baseline.has(entry)).sort(),
    fixed: [...baseline].filter((entry) => !found.has(entry)).sort(),
    remaining: [...found].filter((entry) => baseline.has(entry)).sort(),
  };
}

export async function violations(): Promise<string[]> {
  return [
    ...new Set((await locatedViolations()).map(({ entry }) => entry)),
  ].sort();
}

/**
 * Every violation with the line it is on, or null when it is about the whole
 * file. The entry text is what the baseline stores, so it carries no line.
 */
export async function locatedViolations(): Promise<
  { entry: string; line: number | null }[]
> {
  const out: { entry: string; line: number | null }[] = [];
  const files = await sources();
  const paths = new Set(files.map((file) => file.path));
  for (const file of files) {
    const layer = layerOf(file);
    const add = (rule: string, node?: ts.Node) =>
      out.push({
        entry: `${file.path}: ${rule}`,
        line: node ? lineOf(file.module, node) : null,
      });

    const misplaced =
      file.segments[0] === "core" && layer !== "ui" ? placement(file) : null;
    if (misplaced) add(misplaced);

    if (
      layer === "ui" &&
      file.segments[3] !== "mobile" &&
      !file.path.endsWith(".tsx")
    )
      add("ui/ holds only .tsx");
    if (layer === "hooks" && !basename(file.path).startsWith("use"))
      add("hooks/ holds only use* hooks");

    // Which layer may import which is checked by ESLint (eslint.config.js).
    // Here: only what an import rule cannot express.
    for (const { specifier, typeOnly, node } of imports(file.module)) {
      if (typeOnly) continue;
      if (
        layer === "services" &&
        /^(react|react-dom|react-router|zustand)(\/|$)/.test(specifier)
      ) {
        add(`services stay free of ${specifier}`, node);
      }
    }

    if (layer === "services") {
      for (const { name, node } of serviceState(file.module))
        add(`services hold no state (${name})`, node);
    }

    const from = platformOf(file);
    for (const { specifier, node } of allImports(file.module)) {
      const target = resolveImport(paths, file.path, specifier, from);
      if (!target) continue;
      const to = suffixOf(target);
      if (!to || to === from) continue;
      add(
        `${from ?? "shared"} code cannot import ${to} code (${target})`,
        node,
      );
    }

    const inState = layer === "state";
    const visit = (node: ts.Node): void => {
      if (ts.isIdentifier(node) && BROWSER_STORAGE.has(node.text) && !inState) {
        add(`${node.text} belongs in state/`, node);
      }
      if (
        ts.isCallExpression(node) &&
        ts.isIdentifier(node.expression) &&
        node.expression.text === "createContext" &&
        !inState
      ) {
        add("contexts belong in state/", node);
      }
      ts.forEachChild(node, visit);
    };
    visit(file.module);
  }
  return out;
}

function lineOf(module: ts.SourceFile, node: ts.Node): number {
  return module.getLineAndCharacterOfPosition(node.getStart(module)).line + 1;
}

/**
 * State a service keeps between calls: module-level `let`, writable class
 * fields, and collections the class mutates. Constant lookup tables are fine.
 */
function serviceState(
  module: ts.SourceFile,
): { name: string; node: ts.Node }[] {
  const found: { name: string; node: ts.Node }[] = [];
  const mutated = new Set<string>();
  const findMutations = (node: ts.Node): void => {
    if (
      ts.isCallExpression(node) &&
      ts.isPropertyAccessExpression(node.expression) &&
      /^(set|add|delete|clear|push|splice)$/.test(node.expression.name.text) &&
      ts.isPropertyAccessExpression(node.expression.expression) &&
      node.expression.expression.expression.kind === ts.SyntaxKind.ThisKeyword
    ) {
      mutated.add(node.expression.expression.name.getText(module));
    }
    ts.forEachChild(node, findMutations);
  };
  findMutations(module);
  for (const statement of module.statements) {
    if (
      ts.isVariableStatement(statement) &&
      !(statement.declarationList.flags & ts.NodeFlags.Const)
    ) {
      for (const declaration of statement.declarationList.declarations)
        found.push({
          name: `let ${declaration.name.getText(module)}`,
          node: declaration,
        });
    }
    if (!ts.isClassDeclaration(statement)) continue;
    for (const member of statement.members) {
      if (!ts.isPropertyDeclaration(member)) continue;
      if (
        member.initializer &&
        (ts.isArrowFunction(member.initializer) ||
          ts.isFunctionExpression(member.initializer))
      )
        continue;
      const name = member.name.getText(module);
      const readonly = member.modifiers?.some(
        (modifier) => modifier.kind === ts.SyntaxKind.ReadonlyKeyword,
      );
      if (!readonly || mutated.has(name)) found.push({ name, node: member });
    }
  }
  return found;
}

/** The layer a file lives in, for module and core files. */
function layerOf(file: Source): string | null {
  if (file.segments[0] === "modules") return file.segments[2] ?? null;
  if (file.segments[0] === "core") return file.segments[1] ?? null;
  if (file.segments[0] === "screens") return "ui";
  return null;
}

function imports(module: ts.SourceFile): Import[] {
  return module.statements.flatMap((statement): Import[] => {
    if (
      ts.isImportDeclaration(statement) &&
      ts.isStringLiteral(statement.moduleSpecifier)
    ) {
      const clause = statement.importClause;
      const typeOnly =
        !!clause &&
        (clause.isTypeOnly ||
          (!clause.name &&
            !!clause.namedBindings &&
            ts.isNamedImports(clause.namedBindings) &&
            clause.namedBindings.elements.length > 0 &&
            clause.namedBindings.elements.every(
              (element) => element.isTypeOnly,
            )));
      return [
        {
          specifier: statement.moduleSpecifier.text,
          typeOnly,
          node: statement,
        },
      ];
    }
    if (
      ts.isExportDeclaration(statement) &&
      statement.moduleSpecifier &&
      ts.isStringLiteral(statement.moduleSpecifier)
    ) {
      return [
        {
          specifier: statement.moduleSpecifier.text,
          typeOnly: statement.isTypeOnly,
          node: statement,
        },
      ];
    }
    return [];
  });
}

type Platform = (typeof PLATFORMS)[number];

function suffixOf(path: string): Platform | null {
  return (
    (/\.(web|mobile|desktop)(?:\.tsx?)?$/.exec(path)?.[1] as Platform) ?? null
  );
}

/** In core/, a platform file sits in its platform's folder, and only there. */
function placement(file: Source): string | null {
  const suffix = suffixOf(file.path);
  const folder = file.segments.find((segment) =>
    (PLATFORMS as readonly string[]).includes(segment),
  );
  if (suffix && folder !== suffix)
    return `.${suffix} files belong in ${suffix}/`;
  if (folder && file.segments[file.segments.indexOf("state") + 1] === folder)
    return `state/ is split by kind first, as in state/memory/${folder}/`;
  if (!suffix && folder) return `files in ${folder}/ end in .${folder}`;
  return null;
}

/** By file suffix, or by the ui/<platform>/ folder; null is shared. */
function platformOf(file: Source): Platform | null {
  const folder = file.segments[file.segments.indexOf("ui") + 1];
  return (
    suffixOf(file.path) ??
    (file.segments.includes("ui") &&
    (folder === "web" || folder === "mobile" || folder === "desktop")
      ? folder
      : null)
  );
}

/**
 * The source file an import loads. The importer's own platform wins, then the
 * shared file. Other platforms are tried last, so that importing something that
 * only exists there is reported. Shared code may leave out the platform folder
 * and suffix when both web and mobile have the file: each build picks its own,
 * as mapped in its tsconfig.json. Desktop has no build yet, so it is not
 * required there.
 */
function resolveImport(
  paths: Set<string>,
  importer: string,
  specifier: string,
  from: Platform | null,
): string | null {
  let base: string;
  if (specifier.startsWith("@/")) base = specifier.slice(2);
  else if (specifier.startsWith("."))
    base = posix.join(posix.dirname(importer), specifier);
  else return null;
  base = base.replace(/\.(tsx?|jsx?)$/, "");
  // The layer root first, as written; then each platform's folder.
  const at = (stem: string, platform: Platform | null): string | null => {
    const candidates = [stem];
    const layer =
      /^((?:modules\/[^/]+|core)\/(?:(?:transport|state)\/[^/]+|[^/]+))\/(.+)$/;
    const [, root, rest] = layer.exec(stem) ?? [];
    if (platform && root) candidates.push(`${root}/${platform}/${rest}`);
    for (const candidate of candidates) {
      for (const suffix of platform ? [`.${platform}`, ""] : [""]) {
        for (const extension of [".ts", ".tsx"]) {
          const path = `${candidate}${suffix}${extension}`;
          if (paths.has(path)) return path;
        }
      }
    }
    return null;
  };
  for (const stem of [base, `${base}/index`]) {
    const own = at(stem, from);
    if (own) return own;
    if (!from && at(stem, "web") && at(stem, "mobile")) return null;
    for (const platform of PLATFORMS) {
      const other = at(stem, platform);
      if (other) return other;
    }
  }
  return null;
}

/** imports() plus import(), require() and import("…") types, at any depth. */
function allImports(
  module: ts.SourceFile,
): { specifier: string; node: ts.Node }[] {
  const found: { specifier: string; node: ts.Node }[] = [...imports(module)];
  const visit = (node: ts.Node): void => {
    let argument: ts.Node | undefined;
    if (
      ts.isCallExpression(node) &&
      (node.expression.kind === ts.SyntaxKind.ImportKeyword ||
        (ts.isIdentifier(node.expression) &&
          node.expression.text === "require"))
    )
      argument = node.arguments[0];
    else if (ts.isImportTypeNode(node) && ts.isLiteralTypeNode(node.argument))
      argument = node.argument.literal;
    if (argument && ts.isStringLiteral(argument))
      found.push({ specifier: argument.text, node: argument });
    ts.forEachChild(node, visit);
  };
  visit(module);
  return found;
}

async function moduleNames(): Promise<string[]> {
  const entries = await readdir(join(SOURCE_ROOT, "modules"), {
    withFileTypes: true,
  });
  return entries
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name)
    .sort();
}

let cached: Promise<Source[]> | undefined;
function sources(): Promise<Source[]> {
  cached ??= collect(SOURCE_ROOT).then((paths) =>
    Promise.all(
      paths.map(async (path) => {
        const rel = relative(SOURCE_ROOT, path).split(/[\\/]/).join("/");
        const text = await readFile(path, "utf8");
        return {
          path: rel,
          segments: rel.split("/").slice(0, -1),
          module: ts.createSourceFile(
            path,
            text,
            ts.ScriptTarget.Latest,
            false,
            path.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
          ),
        };
      }),
    ),
  );
  return cached;
}

async function collect(directory: string): Promise<string[]> {
  const entries = await readdir(directory, { withFileTypes: true });
  const files = await Promise.all(
    entries.map(async (entry) => {
      const path = join(directory, entry.name);
      if (entry.isDirectory()) {
        return entry.name === "tests" ? [] : collect(path);
      }
      const source =
        /\.tsx?$/.test(entry.name) &&
        !entry.name.endsWith(".d.ts") &&
        !/\.test\.tsx?$/.test(entry.name);
      return entry.isFile() && source ? [path] : [];
    }),
  );
  return files.flat().sort();
}
