// A shared file imports some modules without a platform folder or suffix, such
// as "@/modules/chat/services/chatSession", and each build supplies its own.
// The mapping is listed once per platform, in that platform's tsconfig.json
// "paths"; Expo reads it from there, and Vite and Vitest through this.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

export function platformSeams(platform: "web" | "mobile") {
  const tsconfig = new URL(`./${platform}/tsconfig.json`, import.meta.url);
  const { paths } = JSON.parse(readFileSync(tsconfig, "utf8")).compilerOptions;
  return Object.entries(paths as Record<string, string[]>)
    .filter(([alias]) => alias.startsWith("@/") && !alias.includes("*"))
    .map(([alias, [target]]) => ({
      find: new RegExp(`^${alias}$`),
      replacement: fileURLToPath(new URL(`${target}.${platform}.ts`, tsconfig)),
    }));
}
