// Adds this app to /workspace/setup.sh, or removes it. Remote runs that file when it replaces the container.
import { existsSync } from "node:fs";
import { chmod, readFile, rename, writeFile } from "node:fs/promises";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const file = process.env.FUTRX_SETUP ?? "/workspace/setup.sh";
const { slug } = JSON.parse(await readFile(path.join(root, "app.json"), "utf8"));
const start = `# >>> app: ${slug}`;
const end = `# <<< app: ${slug}`;

const before = existsSync(file) ? await readFile(file, "utf8") : "#!/usr/bin/env bash\nset -euo pipefail\n";
const from = before.indexOf(`${start}\n`);
const to = before.indexOf(`${end}\n`);
if ((from < 0) !== (to < 0) || to < from) {
  console.error(`${file} has only half of the entry for ${slug}. Repair it by hand.`);
  process.exit(1);
}
const without = from < 0 ? before : before.slice(0, from).replace(/\n\n$/, "\n") + before.slice(to + end.length + 1);
const quoted = `'${root.replaceAll("'", `'\\''`)}/app'`;
const entry = `\n${start}\n# A problem with this app must not keep the others from starting.\n${quoted} install --no-setup || echo "${slug} could not start" >&2\n${end}\n`;
const after = process.argv[2] === "remove" ? without : without.replace(/\n*$/, "\n") + entry;

if (after !== before) {
  await writeFile(`${file}.new`, after);
  await chmod(`${file}.new`, 0o755);
  await rename(`${file}.new`, file);
  console.log(`${process.argv[2] === "remove" ? "Removed from" : "Added to"} ${file}`);
}
