import ts from "../architecture/typescript.ts";
import type { Platform } from "../architecture/layerRules.ts";

export const boundaryPath = "core/ui/web/PlatformBoundary.tsx";

// A binding used outside a boundary remains available to both runtimes.
export function renderPlatforms(
  module: ts.SourceFile,
  resolve: (specifier: string) => string | undefined,
  report: (message: string) => void,
) {
  const bindings = new Map<string, string>();
  const boundaries = new Map<string, Platform>();
  const uses = new Map<string, Set<Platform>>();
  const flags = new Set(["isDesktop"]);
  for (const statement of module.statements) {
    if (
      !ts.isImportDeclaration(statement) ||
      !ts.isStringLiteral(statement.moduleSpecifier)
    )
      continue;
    const specifier = statement.moduleSpecifier.text;
    const clause = statement.importClause;
    if (!clause || clause.isTypeOnly) continue;
    if (clause.name) bindings.set(clause.name.text, specifier);
    const names = clause.namedBindings;
    if (!names) continue;
    if (ts.isNamespaceImport(names)) {
      if (resolve(specifier) === boundaryPath)
        report("Use named imports for WebOnly and DesktopOnly");
      bindings.set(names.name.text, specifier);
      continue;
    }
    for (const item of names.elements) {
      if (item.isTypeOnly) continue;
      const name = item.name.text;
      if (resolve(specifier) === boundaryPath) {
        boundaries.set(
          name,
          (item.propertyName ?? item.name).text === "WebOnly"
            ? "web"
            : "desktop",
        );
      } else bindings.set(name, specifier);
    }
  }

  function contains(
    node: ts.Node,
    predicate: (child: ts.Node) => boolean,
  ): boolean {
    return (
      predicate(node) ||
      !!ts.forEachChild(node, (child) => contains(child, predicate))
    );
  }
  const hasFlag = (node: ts.Node) =>
    contains(node, (child) => ts.isIdentifier(child) && flags.has(child.text));
  const hasJsx = (node: ts.Node) =>
    contains(
      node,
      (child) =>
        ts.isJsxElement(child) ||
        ts.isJsxSelfClosingElement(child) ||
        ts.isJsxFragment(child),
    );
  const lazyNames = new Set<string>();
  // Route components bind a dynamic import through lazy(() => import(...)).
  for (const statement of module.statements) {
    if (!ts.isVariableStatement(statement)) continue;
    for (const declaration of statement.declarationList.declarations) {
      const init = declaration.initializer;
      if (
        !init ||
        !ts.isCallExpression(init) ||
        !ts.isIdentifier(declaration.name) ||
        !["lazy", "React.lazy"].includes(init.expression.getText(module))
      )
        continue;
      const name = declaration.name.text;
      lazyNames.add(name);
      contains(init, (child) => {
        if (
          !ts.isCallExpression(child) ||
          child.expression.kind !== ts.SyntaxKind.ImportKeyword
        )
          return false;
        const path = child.arguments[0];
        if (path && ts.isStringLiteral(path)) bindings.set(name, path.text);
        return true;
      });
    }
  }
  function visit(node: ts.Node, scope?: Platform) {
    if (
      ts.isImportDeclaration(node) ||
      ts.isTypeNode(node) ||
      ts.isJsxClosingElement(node)
    )
      return;
    if (ts.isVariableDeclaration(node) && node.initializer) {
      if (
        ts.isIdentifier(node.name) &&
        hasFlag(node.initializer) &&
        !hasJsx(node.initializer) &&
        !ts.isCallExpression(node.initializer)
      )
        flags.add(node.name.text);
      if (ts.isObjectBindingPattern(node.name)) {
        for (const item of node.name.elements)
          if (
            item.propertyName?.getText(module) === "isDesktop" &&
            ts.isIdentifier(item.name)
          )
            flags.add(item.name.text);
      }
    }
    const condition = ts.isIfStatement(node)
      ? node.expression
      : ts.isConditionalExpression(node)
        ? node.condition
        : ts.isBinaryExpression(node) &&
            [
              ts.SyntaxKind.AmpersandAmpersandToken,
              ts.SyntaxKind.BarBarToken,
            ].includes(node.operatorToken.kind)
          ? node.left
          : undefined;
    const earlyReturn =
      ts.isIfStatement(node) &&
      contains(node.thenStatement, ts.isReturnStatement);
    if (condition && hasFlag(condition) && (hasJsx(node) || earlyReturn)) {
      report(
        `line ${module.getLineAndCharacterOfPosition(node.getStart(module)).line + 1}: use WebOnly or DesktopOnly for platform-specific JSX`,
      );
    }
    if (ts.isJsxElement(node)) {
      const boundary = boundaries.get(
        node.openingElement.tagName.getText(module),
      );
      if (boundary) {
        if (scope && scope !== boundary)
          report("WebOnly and DesktopOnly cannot be nested inside each other");
        scope = boundary;
      }
    }
    if (ts.isIdentifier(node)) {
      const specifier = bindings.get(node.text);
      if (specifier) {
        const supported = uses.get(specifier) ?? new Set<Platform>();
        if (scope) supported.add(scope);
        else {
          supported.add("web");
          supported.add("desktop");
        }
        uses.set(specifier, supported);
      }
    }
    ts.forEachChild(node, (child) => {
      if (ts.isVariableDeclaration(node) && child === node.name) return;
      // The router also lists lazy pages in a preload array.
      if (
        ts.isArrayLiteralExpression(node) &&
        ts.isIdentifier(child) &&
        lazyNames.has(child.text)
      )
        return;
      visit(child, scope);
    });
  }
  visit(module);
  return uses;
}
