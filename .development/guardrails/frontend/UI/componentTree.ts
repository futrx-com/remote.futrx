// Extracts the nested component tree of every screen, for one platform.
//
// A screen is a file under src/screens/<feature>/ui/<platform>/ that no other
// screen file of that platform imports. Its children are the component files
// it imports, and so on down. A component file is a .tsx file; hooks,
// services, models and other .ts files are not part of the tree.
//
// Components are named without their platform, so the web and mobile versions
// of the same component have the same name:
//
//   modules/chat/ui/web/ChatContainer.tsx    → modules/chat/ui/ChatContainer
//   modules/chat/ui/mobile/ChatContainer.tsx → modules/chat/ui/ChatContainer
//   core/layouts/workspace/Workspace.mobile.tsx → core/layouts/workspace/Workspace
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

export { PLATFORMS, type Platform };

/**
 * Platform primitives that have no web counterpart. They are transparent in
 * the tree: whatever one imports counts as imported by the component that
 * uses it, and the primitive itself is not a node. `core/ui/mobile/Dom.tsx`
 * is HTML-shaped markup for React Native (`Div`, `Span`, `Button`, `Ico`), so
 * web's markup and classes carry over; it is not a component of the screen.
 */
const TRANSPARENT = new Set(["core/ui/Dom", "core/ui/Ico"]);

/** A component and the components it imports, in the order it imports them. */
export interface ComponentNode {
  /** Platform-free name, as in `modules/chat/ui/ChatContainer`. */
  name: string;
  /** The file that implements it for this platform, relative to src/. */
  file: string;
  /** Names the parent imports from this file, as in `Menu` from `icons.tsx`. */
  imported: string[];
  /** True when the component is already open higher up this branch. */
  cycle?: boolean;
  children: ComponentNode[];
}

/** Every screen of one platform, keyed by platform-free screen name. */
export type ComponentForest = Map<string, ComponentNode>;

/** `modules/chat/ui/web/Composer.tsx` and `Composer.web.tsx` → `modules/chat/ui/Composer`. */
export function componentName(path: string): string {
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

/** The names an import brings in: `{ Menu }` → Menu, default → default. */
function importedNames(node: ts.Node): string[] {
  if (ts.isExportDeclaration(node)) return ["(re-export)"];
  if (!ts.isImportDeclaration(node)) return ["(dynamic import)"];
  const clause = node.importClause;
  if (!clause) return [];
  const names: string[] = [];
  if (clause.name) names.push(`${clause.name.text} (default)`);
  const bindings = clause.namedBindings;
  if (bindings && ts.isNamespaceImport(bindings))
    names.push(`* as ${bindings.name.text}`);
  else if (bindings)
    for (const element of bindings.elements)
      if (!element.isTypeOnly) names.push(element.name.text);
  return names;
}

function isComponentFile(path: string): boolean {
  return path.endsWith(".tsx");
}

/** The component files `file` imports for `platform`, without repeats. */
function childFiles(
  file: Source,
  paths: Set<string>,
  platform: Platform,
): Map<string, string[]> {
  const found = new Map<string, string[]>();
  for (const { specifier, node, inlineType } of allImports(file.module)) {
    if (inlineType || !importsValue(node)) continue;
    // Every platform resolves the way its own build does: its own files
    // first, then shared ones.
    const target = resolveImport(paths, file.path, specifier, platform)?.target;
    if (!target || target === file.path || !isComponentFile(target)) continue;
    // A file of another platform is a cross-platform import. The
    // architecture check reports it; the tree leaves it out.
    const owner = platformOf(target);
    if (owner && owner !== platform) continue;
    found.set(target, [
      ...new Set([...(found.get(target) ?? []), ...importedNames(node)]),
    ]);
  }
  return found;
}

/** The component tree of every screen of `platform`. */
export async function extractForest(
  platform: Platform,
): Promise<ComponentForest> {
  const all = await sources();
  const byPath = new Map(all.map((file) => [file.path, file]));
  const paths = new Set(byPath.keys());
  const childrenOf = new Map<string, Map<string, string[]>>();
  const children = (path: string): Map<string, string[]> => {
    let found = childrenOf.get(path);
    if (!found) {
      const file = byPath.get(path);
      found = file ? childFiles(file, paths, platform) : new Map();
      childrenOf.set(path, found);
    }
    return found;
  };

  const isScreen = (path: string) =>
    path.startsWith("screens/") &&
    isComponentFile(path) &&
    platformOf(path) === platform;
  const screens = [...paths].filter(isScreen).sort();
  // A screen another screen of this platform imports is nested, not a page.
  const nested = new Set(
    screens.flatMap((path) => [...children(path).keys()].filter(isScreen)),
  );

  const build = (
    path: string,
    open: string[],
    imported: string[],
  ): ComponentNode => {
    const node: ComponentNode = {
      name: componentName(path),
      file: path,
      imported,
      children: [],
    };
    if (open.includes(path)) return { ...node, cycle: true };
    const built = [...children(path)].map(([child, names]) =>
      build(child, [...open, path], names),
    );
    // A transparent child is replaced by its own children, without repeats.
    const seen = new Set<string>();
    const flatten = (list: ComponentNode[]): ComponentNode[] =>
      list.flatMap((child) => {
        if (TRANSPARENT.has(child.name)) return flatten(child.children);
        if (seen.has(child.name)) return [];
        seen.add(child.name);
        return [child];
      });
    node.children = flatten(built);
    return node;
  };

  const forest: ComponentForest = new Map();
  for (const path of screens)
    if (!nested.has(path)) forest.set(componentName(path), build(path, [], []));
  return forest;
}

/**
 * A tree drawn with branch lines. Each line is the component's file name, the
 * names its parent imports from it, and its folder. A component whose subtree
 * is already drawn above it is shown once in full and then marked with `…`.
 */
export function printTree(
  node: ComponentNode,
  drawn: Set<string> = new Set(),
  prefix = "",
  last = true,
  root = true,
): string[] {
  const file = node.name.split("/").pop();
  const folder = node.name.split("/").slice(0, -1).join("/");
  const same = node.imported.length === 1 && node.imported[0] === file;
  const names =
    node.imported.length && !same ? ` { ${node.imported.join(", ")} }` : "";
  const repeated = node.children.length > 0 && drawn.has(node.name);
  const mark = node.cycle ? " (cycle)" : repeated ? " …" : "";
  const branch = root ? "" : last ? "└── " : "├── ";
  const lines = [`${prefix}${branch}${file}${names}  ${folder}${mark}`];
  if (node.cycle || repeated) return lines;
  drawn.add(node.name);
  const next = root ? "" : prefix + (last ? "    " : "│   ");
  node.children.forEach((child, index) =>
    lines.push(
      ...printTree(
        child,
        drawn,
        next,
        index === node.children.length - 1,
        false,
      ),
    ),
  );
  return lines;
}
