import ts from "./typescript.ts";

interface RouteSource {
  path: string;
  module: ts.SourceFile;
}

/** Follow the router's lazy bindings into React Router's element props. */
export function checkWebRoutes(
  router: ts.SourceFile,
  files: RouteSource[],
  resolveImport: (specifier: string) => string | null,
): { entry: string; line: number | null }[] {
  const sources = new Map(files.map((file) => [file.path, file.module]));
  const registered = new Set<string>();
  const routeElements = new Set<string>();
  const problems: { entry: string; line: number | null }[] = [];
  const report = (message: string, node: ts.Node) =>
    problems.push({
      entry: `router.web.tsx: ${message}`,
      line:
        router.getLineAndCharacterOfPosition(node.getStart(router)).line + 1,
    });

  function collectRouteElements(node: ts.Node): void {
    if (
      (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) &&
      node.tagName.getText(router) === "Route"
    ) {
      for (const attribute of node.attributes.properties) {
        if (
          !ts.isJsxAttribute(attribute) ||
          attribute.name.getText(router) !== "element"
        )
          continue;
        function collectComponents(child: ts.Node): void {
          if (
            ts.isJsxOpeningElement(child) ||
            ts.isJsxSelfClosingElement(child)
          )
            routeElements.add(child.tagName.getText(router));
          ts.forEachChild(child, collectComponents);
        }
        ts.forEachChild(attribute, collectComponents);
      }
    }
    ts.forEachChild(node, collectRouteElements);
  }
  collectRouteElements(router);

  for (const statement of router.statements) {
    if (!ts.isVariableStatement(statement)) continue;
    for (const binding of statement.declarationList.declarations) {
      const initializer = binding.initializer;
      if (
        !initializer ||
        !ts.isCallExpression(initializer) ||
        initializer.expression.getText(router) !== "lazy"
      )
        continue;
      inspectLazyImport(initializer, binding.name.getText(router));
    }
  }

  function inspectLazyImport(node: ts.Node, binding: string): void {
    if (
      ts.isCallExpression(node) &&
      node.expression.kind === ts.SyntaxKind.ImportKeyword
    ) {
      const specifier = node.arguments[0];
      if (!specifier || !ts.isStringLiteral(specifier)) {
        report("lazy route imports must use a string literal", node);
        return;
      }
      const path = resolveImport(specifier.text);
      const target = path && sources.get(path);
      if (!target) {
        report(`lazy route import cannot resolve ${specifier.text}`, specifier);
        return;
      }
      const selected = selectedExport(router, node);
      if (!selected || !hasExport(target, selected)) {
        report(
          `lazy route import must select an exported component from ${specifier.text}${selected ? ` (${selected})` : ""}`,
          specifier,
        );
        return;
      }
      if (routeElements.has(binding)) registered.add(path);
    }
    ts.forEachChild(node, (child) => inspectLazyImport(child, binding));
  }

  for (const { path, module } of files) {
    if (!/^screens\/[^/]+\/ui\/web\//.test(path)) continue;
    // Parent screens and exported Page components are route entry points.
    if (
      !path.endsWith("/screen.tsx") &&
      !exportNames(module).some((name) => /Page$/.test(name))
    )
      continue;
    if (!registered.has(path))
      problems.push({
        entry: `${path}: web screen must be registered as a lazy route`,
        line: null,
      });
  }
  return problems;
}

function selectedExport(
  router: ts.SourceFile,
  importCall: ts.CallExpression,
): string | null {
  // The router uses import("...").then((module) => module.Component).
  // Source files are parsed without parent pointers, so find the chain by identity.
  let selection: string | null = "default";
  function visit(node: ts.Node): void {
    if (
      ts.isCallExpression(node) &&
      ts.isPropertyAccessExpression(node.expression) &&
      node.expression.expression === importCall &&
      node.expression.name.text === "then"
    ) {
      const callback = node.arguments[0];
      selection =
        callback &&
        ts.isArrowFunction(callback) &&
        ts.isPropertyAccessExpression(callback.body) &&
        callback.body.expression.getText(router) ===
          callback.parameters[0]?.name.getText(router)
          ? callback.body.name.text
          : null;
    }
    ts.forEachChild(node, visit);
  }
  visit(router);
  return selection;
}

function hasExport(module: ts.SourceFile, name: string): boolean {
  return exportNames(module).includes(name);
}

function exportNames(module: ts.SourceFile): string[] {
  const names: string[] = [];
  for (const statement of module.statements) {
    if (ts.isExportAssignment(statement) && !statement.isExportEquals)
      names.push("default");
    if (
      ts.isExportDeclaration(statement) &&
      !statement.isTypeOnly &&
      statement.exportClause &&
      ts.isNamedExports(statement.exportClause)
    ) {
      for (const element of statement.exportClause.elements)
        if (!element.isTypeOnly) names.push(element.name.text);
    }
    if (!ts.canHaveModifiers(statement)) continue;
    const modifiers = ts.getModifiers(statement);
    if (!modifiers?.some(({ kind }) => kind === ts.SyntaxKind.ExportKeyword))
      continue;
    if (modifiers.some(({ kind }) => kind === ts.SyntaxKind.DefaultKeyword))
      names.push("default");
    else if (
      (ts.isFunctionDeclaration(statement) ||
        ts.isClassDeclaration(statement)) &&
      statement.name
    )
      names.push(statement.name.text);
    else if (ts.isVariableStatement(statement))
      for (const declaration of statement.declarationList.declarations)
        if (ts.isIdentifier(declaration.name))
          names.push(declaration.name.text);
  }
  return names;
}
