// Compares each platform's screen trees with the web reference.
//
// Web is the reference. For every web screen, mobile and desktop must have the
// same screen, which imports the same components, which import the same
// components, all the way down. A difference at any depth is a violation:
//
//   - a screen web has that the platform lacks
//   - a component web imports that the platform's version does not
//
//   - a component the platform imports that web's version does not
//   - an empty file: a component file that only imports or re-exports another
//     file (`export { default } from "…"`), so it renders nothing itself. A
//     screen or component must be written out, not pointed at another one.
//
// The structure is identical, not just a superset: a component in the wrong
// place is an extra at one level and a missing one at another. The one
// allowance is a whole extra screen, such as mobile's Welcome screen.
//
// Violations are frozen in ui-baseline.json, like the architecture baseline: a
// new one fails, and so does a baseline entry that no longer happens.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import ts from "../architecture/typescript.ts";
import { platformOf, sources } from "../architecture/layerRules.ts";
import {
  extractForest,
  type ComponentForest,
  type ComponentNode,
  type Platform,
} from "./componentTree.ts";

export const REFERENCE: Platform = "web";
// Platforms compared with the reference. Desktop is left out until the desktop
// app starts: add "desktop" here then, and its missing screens will show up.
export const COMPARED: readonly Platform[] = ["mobile"];
export const UI_BASELINE_PATH = fileURLToPath(
  new URL("./ui-baseline.json", import.meta.url),
);

export interface TreeViolation {
  /** Stable text kept in the baseline. */
  entry: string;
  platform: Platform;
  kind:
    | "missing-screen"
    | "missing-component"
    | "extra-component"
    | "empty-file";
  /** Names from the screen down to the component whose imports differ. */
  trail: string[];
  /** The screen or component that is missing or extra. */
  component: string;
  /** Source file to point at, relative to src/. */
  file: string;
}

function compareNodes(
  platform: Platform,
  reference: ComponentNode,
  actual: ComponentNode,
  trail: string[],
  out: TreeViolation[],
): void {
  const here = [...trail, reference.name];
  // A cycle node is a stub: its children are compared where it is first open.
  if (reference.cycle || actual.cycle) return;
  const referenceChildren = new Map(reference.children.map((c) => [c.name, c]));
  const actualChildren = new Map(actual.children.map((c) => [c.name, c]));
  const at = `${platform}: ${here.join(" > ")}`;
  for (const [name] of referenceChildren)
    if (!actualChildren.has(name))
      out.push({
        entry: `${at}: missing ${name}`,
        platform,
        kind: "missing-component",
        trail: here,
        component: name,
        file: actual.file,
      });
  for (const [name, child] of actualChildren)
    if (!referenceChildren.has(name))
      out.push({
        entry: `${at}: extra ${name}`,
        platform,
        kind: "extra-component",
        trail: here,
        component: name,
        file: child.file,
      });
  for (const [name, child] of referenceChildren) {
    const other = actualChildren.get(name);
    if (other) compareNodes(platform, child, other, here, out);
  }
}

export function compareForests(
  platform: Platform,
  reference: ComponentForest,
  actual: ComponentForest,
): TreeViolation[] {
  const out: TreeViolation[] = [];
  for (const [name, node] of reference) {
    const other = actual.get(name);
    if (!other)
      out.push({
        entry: `${platform}: ${name}: screen is missing`,
        platform,
        kind: "missing-screen",
        trail: [],
        component: name,
        file: node.file,
      });
    else compareNodes(platform, node, other, [], out);
  }
  return out;
}

/** True when the file declares nothing of its own: only imports, re-exports and blank space. */
function isEmptyComponent(module: ts.SourceFile): boolean {
  if (module.statements.length === 0) return true;
  return module.statements.every(
    (statement) =>
      ts.isImportDeclaration(statement) ||
      (ts.isExportDeclaration(statement) && !!statement.moduleSpecifier),
  );
}

/** Component files that only import or re-export another file. */
export async function emptyFileViolations(): Promise<TreeViolation[]> {
  const platforms: readonly Platform[] = [REFERENCE, ...COMPARED];
  const out: TreeViolation[] = [];
  for (const file of await sources()) {
    const platform = platformOf(file.path);
    if (!platform || !platforms.includes(platform)) continue;
    if (!file.path.endsWith(".tsx") || !isEmptyComponent(file.module)) continue;
    out.push({
      entry: `${platform}: ${file.path}: empty file`,
      platform,
      kind: "empty-file",
      trail: [],
      component: file.path,
      file: file.path,
    });
  }
  return out;
}

export async function treeViolations(): Promise<TreeViolation[]> {
  const reference = await extractForest(REFERENCE);
  const out: TreeViolation[] = await emptyFileViolations();
  for (const platform of COMPARED) {
    out.push(
      ...compareForests(platform, reference, await extractForest(platform)),
    );
  }
  return out;
}

export function readUiBaseline(): string[] {
  return JSON.parse(readFileSync(UI_BASELINE_PATH, "utf8")) as string[];
}

export async function compareWithUiBaseline(): Promise<{
  all: TreeViolation[];
  added: TreeViolation[];
  fixed: string[];
  remaining: string[];
}> {
  const all = await treeViolations();
  const found = new Set(all.map((violation) => violation.entry));
  const baseline = new Set(readUiBaseline());
  return {
    all,
    added: all.filter((violation) => !baseline.has(violation.entry)),
    fixed: [...baseline].filter((entry) => !found.has(entry)),
    remaining: [...found].filter((entry) => baseline.has(entry)),
  };
}
