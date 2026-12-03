import { registerHooks } from "node:module";
import { resolve as resolvePath } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const sourceRoot = fileURLToPath(new URL("../src/", import.meta.url));

registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier.startsWith("@/")) {
      const [sourcePath, query] = specifier.slice(2).split("?", 2);
      const sourceUrl = pathToFileURL(resolvePath(sourceRoot, sourcePath));
      if (query) sourceUrl.search = query;
      return nextResolve(sourceUrl.href, context);
    }
    return nextResolve(specifier, context);
  },
});
