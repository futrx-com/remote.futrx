// Runs the guardrails: ./app check. With --built it looks at the finished build instead of the code.
import { execFile } from "node:child_process";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { promisify } from "node:util";

import { checkFrontend } from "./frontend.mjs";
import { checkPwa } from "./pwa.mjs";
import { checkWhole } from "./whole-app.mjs";

const read = async (file) => JSON.parse(await readFile(path.join(import.meta.dirname, file), "utf8"));

export async function checkBackend(root) {
  const { stdout } = await promisify(execFile)("go", ["run", ".", path.join(root, "backend")], { cwd: path.join(import.meta.dirname, "backend"), maxBuffer: 1 << 26 });
  return JSON.parse(stdout);
}

// An old exception stays known without its line, because lines move.
const keyOf = ({ rule, file, message }) => `${rule} | ${file} | ${message}`;

export async function check(root, { built = false, dist } = {}) {
  const rules = await read("rules.json");
  const lists = await Promise.all(built ? [checkPwa(root, dist)] : [checkBackend(root), checkFrontend(root, rules), checkWhole(root, rules)]);
  return lists.flat().sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line);
}

if (process.argv[1] === import.meta.filename) {
  const built = process.argv.includes("--built");
  const dist = process.argv.find((arg) => arg.startsWith("--dist="))?.slice("--dist=".length);
  const findings = await check(path.resolve(import.meta.dirname, ".."), { built, dist });
  const known = built ? [] : await read("baseline.json");
  const keys = new Set(findings.map(keyOf));
  const fresh = findings.filter((finding) => !known.includes(keyOf(finding)));
  const solved = known.filter((key) => !keys.has(key));
  if (process.argv.includes("--prune") && solved.length) {
    await writeFile(path.join(import.meta.dirname, "baseline.json"), `${JSON.stringify(known.filter((key) => keys.has(key)), null, 2)}\n`);
    console.log(`Forgot ${solved.length} old exceptions that are solved.`);
  } else if (solved.length) {
    console.log(`${solved.length} old exceptions are solved. Forget them with: ./app check --prune`);
  }
  fresh.forEach(({ rule, file, line, message }) => console.log(`${file}:${line}  ${message}  [${rule}]`));
  console.log(fresh.length ? `\n${fresh.length} to fix. guardrails/README.md says why each rule exists.` : `${built ? "The build" : "The code"} follows all rules.`);
  process.exitCode = fresh.length || (solved.length && !process.argv.includes("--prune")) ? 1 : 0;
}
