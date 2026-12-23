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
// UI folders declare the platform. Non-UI layers use file suffixes.
//
// A file named *.web.*, *.mobile.* or *.desktop.* belongs to that platform; one
// with no platform suffix is shared. In every layer, code imports its own
// platform's files and shared ones; shared code imports shared ones only.
//
// Existing violations are frozen in architecture-baseline.json. A new violation
// fails, and so does a baseline entry that no longer happens, so the list can
// only shrink.
import { existsSync, readFileSync, statSync } from "node:fs";
import { readdir, readFile } from "node:fs/promises";
import { basename, join, posix, relative } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "./typescript.ts";
import { checkWebRoutes } from "./webRoutes.ts";

export const SOURCE_ROOT = fileURLToPath(
  new URL("../../../../frontend/src/", import.meta.url),
);
export const BASELINE_PATH = fileURLToPath(
  new URL("./architecture-baseline.json", import.meta.url),
);
export const PLATFORMS = ["web", "mobile", "desktop"] as const;
const TEST_ROOT = /^(?:core\/|(?:modules|screens)\/[^/]+\/)?tests(?=\/|$)/;
const TEST_FILE = /\.(?:test|spec)(?:\.(?:web|mobile|desktop))?\.[cm]?[jt]sx?$/;
const FLAT_LAYERS = [
  "constants",
  "hooks",
  "models",
  "services",
  "state",
  "transport",
  "tests",
];
const REQUIRED_LAYERS = ["ui", ...FLAT_LAYERS];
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

export interface Source {
  path: string;
  segments: string[];
  module: ts.SourceFile;
}

interface Import {
  specifier: string;
  node: ts.Statement;
}

/** Missing or misplaced folders and test files in the frontend source. */
export async function layoutProblems(): Promise<string[]> {
  const problems: string[] = [];
  for (const name of await moduleNames()) {
    const base = join(SOURCE_ROOT, "modules", name);
    for (const layer of REQUIRED_LAYERS) {
      if (
        !statSync(join(base, layer), { throwIfNoEntry: false })?.isDirectory()
      )
        problems.push(`modules/${name}/${layer} is missing`);
    }
    if (!existsSync(join(base, "README.md")))
      problems.push(`modules/${name}/README.md is missing`);
    for (const entry of await readdir(base)) {
      if (!ALLOWED_TOP_LEVEL.has(entry))
        problems.push(`modules/${name}/${entry} is not a layer`);
    }
    for (const layer of FLAT_LAYERS) {
      if (layer === "tests") continue;
      if (
        !statSync(join(base, layer), { throwIfNoEntry: false })?.isDirectory()
      )
        continue;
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
    if (existsSync(join(base, "ui", "mobile", "Screen.tsx")))
      problems.push(
        `modules/${name}/ui/mobile/Screen.tsx belongs in src/screens/${name}/ui/mobile/`,
      );
  }
  const entries = await readdir(SOURCE_ROOT, {
    recursive: true,
    withFileTypes: true,
  });
  for (const entry of entries) {
    const path = relative(SOURCE_ROOT, join(entry.parentPath, entry.name))
      .split(/[\\/]/)
      .join("/");
    const segments = path.split("/");
    const testRoot = TEST_ROOT.exec(path)?.[0];
    const uiRoot = uiRootLength(segments);
    const platform = uiPlatform(segments);
    if (segments[0] === "screens" && segments.length > 1) {
      const areaRoot = segments.length === 2;
      if (
        (areaRoot && !entry.isDirectory()) ||
        (!areaRoot &&
          !uiRoot &&
          !testRoot &&
          path !== `screens/${segments[1]}/README.md`)
      )
        problems.push(`${path} belongs under its screen area's ui/ or tests/`);
    }
    if (entry.isDirectory()) {
      if (segments[0] === "modules" && entry.name === "utils" && !testRoot)
        problems.push(`${path} is a utils folder inside a module`);
      if (entry.name === "tests" && path !== testRoot)
        problems.push(`${path} is a nested tests directory`);
      if (segments.length === uiRoot) {
        for (const platform of PLATFORMS) {
          const directory = join(SOURCE_ROOT, path, platform);
          if (!statSync(directory, { throwIfNoEntry: false })?.isDirectory())
            problems.push(
              `${path}/${platform} is a missing UI platform folder`,
            );
        }
        const empty = await Promise.all(
          PLATFORMS.map(async (platform) =>
            (
              await readdir(join(SOURCE_ROOT, path, platform), {
                recursive: true,
              }).catch(() => [])
            ).every((name) => basename(name) === ".gitkeep"),
          ),
        );
        if (empty.every(Boolean))
          problems.push(
            `${path} is empty: every platform folder holds only .gitkeep`,
          );
      }
      if (
        PLATFORMS.some((platform) => platform === entry.name) &&
        (segments.length !== uiRoot + 1 || !platform)
      )
        problems.push(`${path} is a platform folder outside UI`);
    } else {
      if (
        segments[0] === "screens" &&
        platform &&
        entry.name !== "screen.tsx" &&
        /^(?:Screen|index)\.tsx$/.test(entry.name)
      )
        problems.push(`${path} must use screen.tsx for a parent screen`);
      if (TEST_FILE.test(entry.name) && !testRoot)
        problems.push(`${path} is a test file outside a tests directory`);
      if (uiRoot && !platform)
        problems.push(`${path} is a UI file outside a platform folder`);
      if (uiRoot && /\.(web|mobile|desktop)(?=\.|$)/.test(entry.name))
        problems.push(`${path} has a UI platform suffix`);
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

    if (
      layer === "ui" &&
      platformOf(file.path) !== "mobile" &&
      !file.path.endsWith(".tsx")
    )
      add("ui/ holds only .tsx");
    if (
      layer === "ui" &&
      file.path.endsWith(".tsx") &&
      file.module.statements.every(
        (statement) =>
          ts.isImportDeclaration(statement) ||
          (ts.isExportDeclaration(statement) && !!statement.moduleSpecifier),
      )
    )
      add("ui/ file declares nothing, it only imports or re-exports");
    if (layer === "hooks" && !basename(file.path).startsWith("use"))
      add("hooks/ holds only use* hooks");

    // Which layer may import which is checked by ESLint (eslint.config.js).
    // Here: only what an import rule cannot express.
    for (const { specifier, node } of allImports(file.module)) {
      if (
        layer === "services" &&
        /^(react|react-dom|react-native|react-router|react-router-dom|zustand)(\/|$)/.test(
          specifier,
        )
      ) {
        add(`services stay free of ${specifier}`, node);
      }
    }

    if (layer === "services") {
      for (const { name, node } of serviceState(file.module))
        add(`services hold no state (${name})`, node);
    }

    const from = platformOf(file.path);
    for (const { specifier, node, inlineType } of allImports(file.module)) {
      const resolved = resolveImport(paths, file.path, specifier, from);
      if (!resolved) continue;
      const { target, sharedSeam } = resolved;
      const to = platformOf(target);
      const [targetRoot, targetOwner, targetLayer] = target.split("/");
      const [root, owner] = file.segments;
      if (inlineType) {
        const dependencyLayer =
          targetRoot === "core" ? targetOwner : targetLayer;
        if (
          (layer === "ui" &&
            ["services", "state", "transport"].includes(dependencyLayer)) ||
          (layer === "hooks" && dependencyLayer === "transport") ||
          (layer === "services" &&
            ["state", "ui", "hooks", "layouts"].includes(dependencyLayer))
        )
          add(
            `${layer} cannot use an inline type import from ${dependencyLayer} (${target})`,
            node,
          );
        if (
          root === "core" &&
          targetRoot === "modules" &&
          !["layouts", "providers"].includes(owner)
        )
          add(
            `shared core layers never import feature modules (${target})`,
            node,
          );
      }
      if (
        root === "modules" &&
        targetRoot === "modules" &&
        owner !== targetOwner &&
        !["hooks", "models", "constants"].includes(targetLayer)
      ) {
        add(
          `cross-module imports must use hooks, models, or constants (${target})`,
          node,
        );
      }
      if (sharedSeam || !to || to === from) continue;
      add(
        `${from ?? "shared"} code cannot import ${to} code (${target})`,
        node,
      );
    }

    const inState = layer === "state";
    const contextFactories = new Set(["createContext"]);
    const reactNamespaces = new Set<string>();
    for (const statement of file.module.statements) {
      if (
        !ts.isImportDeclaration(statement) ||
        !ts.isStringLiteral(statement.moduleSpecifier) ||
        statement.moduleSpecifier.text !== "react"
      )
        continue;
      const clause = statement.importClause;
      if (clause?.name) reactNamespaces.add(clause.name.text);
      const bindings = clause?.namedBindings;
      if (bindings && ts.isNamespaceImport(bindings))
        reactNamespaces.add(bindings.name.text);
      if (bindings && ts.isNamedImports(bindings))
        for (const binding of bindings.elements)
          if ((binding.propertyName ?? binding.name).text === "createContext")
            contextFactories.add(binding.name.text);
    }
    const visit = (node: ts.Node): void => {
      if (ts.isIdentifier(node) && BROWSER_STORAGE.has(node.text) && !inState) {
        add(`${node.text} belongs in state/`, node);
      }
      if (
        ts.isCallExpression(node) &&
        ((ts.isIdentifier(node.expression) &&
          contextFactories.has(node.expression.text)) ||
          (ts.isPropertyAccessExpression(node.expression) &&
            node.expression.name.text === "createContext" &&
            ts.isIdentifier(node.expression.expression) &&
            reactNamespaces.has(node.expression.expression.text))) &&
        !inState
      ) {
        add("contexts belong in state/", node);
      }
      ts.forEachChild(node, visit);
    };
    visit(file.module);
  }
  const router = files.find((file) => file.path === "router.web.tsx");
  if (router)
    out.push(
      ...checkWebRoutes(
        router.module,
        files,
        (specifier) =>
          resolveImport(paths, router.path, specifier, "web")?.target ?? null,
      ),
    );
  else out.push({ entry: "router.web.tsx: web router is missing", line: null });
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
  const moduleBindings = new Set<string>();
  for (const statement of module.statements)
    if (ts.isVariableStatement(statement))
      for (const declaration of statement.declarationList.declarations)
        if (ts.isIdentifier(declaration.name))
          moduleBindings.add(declaration.name.text);
  const mutatingMethod =
    /^(set|add|delete|clear|push|pop|shift|unshift|splice|sort|reverse|fill|copyWithin)$/;
  const findMutations = (node: ts.Node): void => {
    if (
      ts.isCallExpression(node) &&
      ts.isPropertyAccessExpression(node.expression) &&
      mutatingMethod.test(node.expression.name.text)
    ) {
      const receiver = node.expression.expression;
      if (
        ts.isPropertyAccessExpression(receiver) &&
        receiver.expression.kind === ts.SyntaxKind.ThisKeyword
      )
        mutated.add(receiver.name.text);
      if (ts.isIdentifier(receiver) && moduleBindings.has(receiver.text))
        found.push({ name: receiver.text, node });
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
      return [
        {
          specifier: statement.moduleSpecifier.text,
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
          node: statement,
        },
      ];
    }
    return [];
  });
}

export type Platform = (typeof PLATFORMS)[number];

function suffixOf(path: string): Platform | null {
  return (
    (/\.(web|mobile|desktop)(?:\.tsx?)?$/.exec(path)?.[1] as Platform) ?? null
  );
}

function uiRootLength(segments: string[]): number {
  if (segments[0] === "core" && segments[1] === "ui") return 2;
  if (
    (segments[0] === "modules" || segments[0] === "screens") &&
    segments[2] === "ui"
  )
    return 3;
  return 0;
}

function uiPlatform(segments: string[]): Platform | null {
  const uiRoot = uiRootLength(segments);
  if (!uiRoot) return null;
  return PLATFORMS.find((platform) => platform === segments[uiRoot]) ?? null;
}

export function platformOf(path: string): Platform | null {
  return uiPlatform(path.split("/").slice(0, -1)) ?? suffixOf(path);
}

/**
 * The importer's platform wins, followed by shared files. Other platforms
 * are tried last to detect cross-platform imports. Shared code can omit the
 * suffix when both web and mobile implement the same path.
 */
export function resolveImport(
  paths: Set<string>,
  importer: string,
  specifier: string,
  from: Platform | null,
): { target: string; sharedSeam?: boolean } | null {
  let base: string;
  if (specifier.startsWith("@/")) base = specifier.slice(2);
  else if (specifier.startsWith("."))
    base = posix.join(posix.dirname(importer), specifier);
  else return null;
  base = base.replace(/\.(tsx?|jsx?)$/, "");
  const at = (stem: string, platform: Platform | null): string | null => {
    for (const suffix of platform ? [`.${platform}`, ""] : [""]) {
      for (const extension of [".ts", ".tsx"]) {
        const path = `${stem}${suffix}${extension}`;
        if (paths.has(path)) return path;
      }
    }
    return null;
  };
  for (const stem of [base, `${base}/index`]) {
    const own = at(stem, from);
    if (own) return { target: own };
    if (!from && !suffixOf(stem)) {
      const web = at(stem, "web");
      if (web && at(stem, "mobile")) return { target: web, sharedSeam: true };
    }
    for (const platform of PLATFORMS) {
      const other = at(stem, platform);
      if (other) return { target: other };
    }
  }
  return null;
}

/** imports() plus import(), require() and import("…") types, at any depth. */
export function allImports(
  module: ts.SourceFile,
): { specifier: string; node: ts.Node; inlineType?: boolean }[] {
  const found: { specifier: string; node: ts.Node; inlineType?: boolean }[] = [
    ...imports(module),
  ];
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
      found.push({
        specifier: argument.text,
        node: argument,
        inlineType: ts.isImportTypeNode(node),
      });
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
export function sources(): Promise<Source[]> {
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
        !TEST_FILE.test(entry.name);
      return entry.isFile() && source ? [path] : [];
    }),
  );
  return files.flat().sort();
}
