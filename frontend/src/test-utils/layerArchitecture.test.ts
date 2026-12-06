// Every module (and core/) separates the same layers:
//
//   components/  presentation: .tsx components and their effects
//   hooks/       Preact glue (`use*`) between components, state and services
//   state/       contexts, stores and browser storage
//   services/    Remote's business rules, free of Preact
//   utils/       generic helpers that would work in any app
//
// These checks keep the layers from drifting back together.
import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import { basename, join, relative } from "node:path";
import { test } from "vitest";
import { fileURLToPath } from "node:url";
import ts from "typescript";

const SOURCE_ROOT = fileURLToPath(new URL("../", import.meta.url));
const BROWSER_STORAGE = new Set(["localStorage", "sessionStorage", "indexedDB"]);

// Known crossings, each with the reason it is allowed.
const ALLOWED_IMPORTS: Record<string, string[]> = {
  // The extension API hands applications the toolbar's DOM tooltip.
  "modules/extensions/services/extensionApi.ts": ["@/ui/workspaceActionTooltip.ts"],
};

interface Source {
  path: string;
  segments: string[];
  module: ts.SourceFile;
}

test("components/ holds only .tsx components", async () => {
  const offenders = (await sources())
    .filter((file) => file.segments.includes("components") && !file.path.endsWith(".tsx"))
    .map((file) => file.path);
  assert.deepEqual(offenders, [], "move helpers to services/ or utils/, types to models/");
});

test("hooks/ holds only use* hooks", async () => {
  const offenders = (await sources())
    .filter((file) => file.segments.includes("hooks") && !basename(file.path).startsWith("use"))
    .map((file) => file.path);
  assert.deepEqual(offenders, [], "move plain functions to services/ or utils/");
});

test("services/ and utils/ stay free of Preact and presentation", async () => {
  const offenders: string[] = [];
  for (const file of await sources()) {
    const inUtils = file.segments.includes("utils");
    if (!inUtils && !file.segments.includes("services")) continue;
    for (const specifier of importSpecifiers(file.module)) {
      if ((ALLOWED_IMPORTS[file.path] ?? []).includes(specifier)) continue;
      const presentation =
        /^(preact|zustand)(\/|$)/.test(specifier) ||
        specifier.startsWith("@/ui/") ||
        /\/(components|hooks)\//.test(specifier);
      const featureCodeInUtils = inUtils && specifier.startsWith("@/modules/") &&
        !specifier.includes("/utils/");
      if (presentation || featureCodeInUtils) offenders.push(`${file.path} -> ${specifier}`);
    }
  }
  assert.deepEqual(offenders, []);
});

test("browser storage and contexts live in state/", async () => {
  const offenders: string[] = [];
  for (const file of await sources()) {
    if (file.segments.includes("state")) continue;
    const visit = (node: ts.Node): void => {
      const line = file.module.getLineAndCharacterOfPosition(node.getStart(file.module)).line + 1;
      if (ts.isIdentifier(node) && BROWSER_STORAGE.has(node.text)) {
        offenders.push(`${file.path}:${line} uses ${node.text}`);
      }
      if (
        ts.isCallExpression(node) && ts.isIdentifier(node.expression) &&
        node.expression.text === "createContext"
      ) {
        offenders.push(`${file.path}:${line} creates a context`);
      }
      ts.forEachChild(node, visit);
    };
    visit(file.module);
  }
  assert.deepEqual(offenders, []);
});

function importSpecifiers(module: ts.SourceFile): string[] {
  return module.statements.flatMap((statement) =>
    (ts.isImportDeclaration(statement) || ts.isExportDeclaration(statement)) &&
    statement.moduleSpecifier && ts.isStringLiteral(statement.moduleSpecifier)
      ? [statement.moduleSpecifier.text]
      : []);
}

let cached: Promise<Source[]> | undefined;
function sources(): Promise<Source[]> {
  cached ??= collect(SOURCE_ROOT).then((paths) => Promise.all(paths.map(async (path) => {
    const rel = relative(SOURCE_ROOT, path).split(/[\\/]/).join("/");
    const text = await readFile(path, "utf8");
    return {
      path: rel,
      segments: rel.split("/").slice(0, -1),
      module: ts.createSourceFile(path, text, ts.ScriptTarget.Latest, false,
        path.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS),
    };
  })));
  return cached;
}

async function collect(directory: string): Promise<string[]> {
  const entries = await readdir(directory, { withFileTypes: true });
  const files = await Promise.all(entries.map(async (entry) => {
    const path = join(directory, entry.name);
    if (entry.isDirectory()) {
      return entry.name === "tests" || entry.name === "test-utils" ? [] : collect(path);
    }
    const source = /\.tsx?$/.test(entry.name) && !entry.name.endsWith(".d.ts") &&
      !/\.test\.tsx?$/.test(entry.name);
    return entry.isFile() && source ? [path] : [];
  }));
  return files.flat().sort();
}
