// Compare the commands Remote actually launches. Ignore wrapped help text,
// including examples of flags from other commands.
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

export function flags(help) {
  const names = new Set();
  const options = help
    .replace(/\x1b\[[\d;]*m/g, "")
    .split(/^Options:\s*$/im)
    .at(-1)
    .split(/^(?:Available subcommands|Commands):/im)[0];
  for (const line of options.split("\n")) {
    const match = line.match(
      /^ {1,8}(-{1,2}[a-zA-Z][\w-]*(?:,\s*-{1,2}[a-zA-Z][\w-]*)*)(?=\s|=|$)/,
    );
    if (match) for (const flag of match[1].split(/,\s*/)) names.add(flag);
  }
  if (!names.size)
    throw new Error(
      "No launch flags detected. Check CLI installation and help format.",
    );
  return [...names].sort();
}

export function changes(before, after) {
  const from = flags(before),
    to = flags(after);
  return {
    added: to.filter((name) => !from.includes(name)),
    removed: from.filter((name) => !to.includes(name)),
  };
}

if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(process.argv[1]).href
) {
  const [oldPath, newPath] = process.argv.slice(2);
  const result = changes(
    readFileSync(oldPath, "utf8"),
    readFileSync(newPath, "utf8"),
  );
  console.log("## Launch flags for manifest review");
  for (const key of ["added", "removed"])
    console.log(
      `- ${key}: ${result[key].map((flag) => "`" + flag + "`").join(", ") || "none"}`,
    );
  console.log(
    "Check new flags for headless compatibility and review existing mappings for removed flags. Environment variables and protocol fields need separate review.",
  );
}
