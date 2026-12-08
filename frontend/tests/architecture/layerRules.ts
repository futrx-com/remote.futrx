// Every module has the same layers (see npm run new-module):
//
//   ui/                 markup and the component's own lifecycle effects
//   hooks/              glue: the only way ui/ reaches state and services
//   services/           pure business logic, no state management
//   state/memory/       in-memory state owned by this module: contexts, stores, providers
//   state/persistent/   browser storage (localStorage, sessionStorage, IndexedDB)
//   transport/          how services reach the backend (http/, socket/)
//   models/             types and interfaces used only by this module
//   constants/          every constant of this module
//   utils/              stateless helpers and presentation formatting
//   tests/              all tests, mirroring the folders above
//   router.tsx          the pages this module mounts (combined in app/routes.ts)
//
// Flow: ui → hooks → services / state → transport.
//
// Existing violations are frozen in architecture-baseline.json. A new violation
// fails, and so does a baseline entry that no longer happens, so the list can
// only shrink.
import { existsSync, readFileSync } from "node:fs";
import { readdir, readFile } from "node:fs/promises";
import { basename, join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

export const SOURCE_ROOT = fileURLToPath(
  new URL("../../src/", import.meta.url),
);
export const BASELINE_PATH = fileURLToPath(
  new URL("./architecture-baseline.json", import.meta.url),
);
const REQUIRED_LAYERS = [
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
  "tests",
];
const ALLOWED_TOP_LEVEL = new Set([
  "ui",
  "hooks",
  "services",
  "state",
  "transport",
  "models",
  "constants",
  "utils",
  "tests",
  "README.md",
  "router.tsx",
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
    if (!existsSync(join(base, "router.tsx")))
      problems.push(`modules/${name}/router.tsx is missing`);
    for (const entry of await readdir(base)) {
      if (!ALLOWED_TOP_LEVEL.has(entry))
        problems.push(`modules/${name}/${entry} is not a layer`);
    }
    for (const entry of await readdir(join(base, "state")).catch(() => [])) {
      if (entry !== "memory" && entry !== "persistent")
        problems.push(
          `modules/${name}/state/${entry} is not memory/ or persistent/`,
        );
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
  const out: string[] = [];
  for (const file of await sources()) {
    const layer = layerOf(file);

    if (layer === "ui" && !file.path.endsWith(".tsx"))
      out.push(`${file.path}: ui/ holds only .tsx`);
    if (layer === "hooks" && !basename(file.path).startsWith("use"))
      out.push(`${file.path}: hooks/ holds only use* hooks`);

    // Which layer may import which is checked by ESLint (eslint.config.js).
    // Here: only what an import rule cannot express.
    for (const { specifier, typeOnly } of imports(file.module)) {
      if (typeOnly) continue;
      if (layer === "services" && /^(preact|zustand)(\/|$)/.test(specifier)) {
        out.push(`${file.path}: services stay free of ${specifier}`);
      }
    }

    if (layer === "services") {
      for (const name of serviceState(file.module))
        out.push(`${file.path}: services hold no state (${name})`);
    }

    const inPersistent = file.path.includes("/state/persistent/");
    const inState = file.path.includes("/state/");
    const visit = (node: ts.Node): void => {
      if (
        ts.isIdentifier(node) &&
        BROWSER_STORAGE.has(node.text) &&
        !inPersistent
      ) {
        out.push(`${file.path}: ${node.text} belongs in state/persistent/`);
      }
      if (
        ts.isCallExpression(node) &&
        ts.isIdentifier(node.expression) &&
        node.expression.text === "createContext" &&
        !inState
      ) {
        out.push(`${file.path}: contexts belong in state/memory/`);
      }
      ts.forEachChild(node, visit);
    };
    visit(file.module);
  }
  return [...new Set(out)].sort();
}

/**
 * State a service keeps between calls: module-level `let`, writable class
 * fields, and collections the class mutates. Constant lookup tables are fine.
 */
function serviceState(module: ts.SourceFile): string[] {
  const found: string[] = [];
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
        found.push(`let ${declaration.name.getText(module)}`);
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
      if (!readonly || mutated.has(name)) found.push(name);
    }
  }
  return found;
}

/** The layer a file lives in, for module and core files. */
function layerOf(file: Source): string | null {
  if (file.segments[0] === "modules") return file.segments[2] ?? null;
  if (file.segments[0] === "core") return file.segments[1] ?? null;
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
      return [{ specifier: statement.moduleSpecifier.text, typeOnly }];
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
        },
      ];
    }
    return [];
  });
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
