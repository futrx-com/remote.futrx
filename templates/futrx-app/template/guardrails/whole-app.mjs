// Rules that are about the whole app: names, sizes, packages and secrets.
import { execFile } from "node:child_process";
import { existsSync } from "node:fs";
import { readFile, readdir, stat } from "node:fs/promises";
import path from "node:path";
import { promisify } from "node:util";

const SKIPPED = new Set([".git", ".data", "node_modules", "dist", "dist.new", "dist.old", "bin", ".cache"]);
const TEXT = /\.(go|mod|ts|tsx|js|mjs|css|sql|sh|html|json|md|service)$|\/app$/;
const SECRETS = [/-----BEGIN [A-Z ]*PRIVATE KEY-----/, /\bsk-[A-Za-z0-9_-]{20,}/, /\bgh[pousr]_[A-Za-z0-9]{30,}/, /\bAIza[\w-]{30,}/, /\bAKIA[0-9A-Z]{16}\b/, /\bxox[baprs]-[\w-]{10,}/, /\bGOCSPX-[\w-]{20,}/];

async function filesIn(folder, base = "") {
  const entries = await readdir(path.join(folder, base), { withFileTypes: true });
  const lists = await Promise.all(entries.filter(({ name }) => !SKIPPED.has(name)).map((entry) => (entry.isDirectory() ? filesIn(folder, path.join(base, entry.name)) : [path.join(base, entry.name)])));
  return lists.flat();
}

export async function checkWhole(root, rules) {
  const findings = [];
  const report = (rule, file, line, message) => findings.push({ rule, file, line, message });
  const files = await filesIn(root);
  for (const file of files) {
    const words = path.basename(file).split(".")[0].split("-");
    const folder = path.basename(path.dirname(file));
    if (/^(backend|frontend\/src)\//.test(file) && [words.at(-1), folder].some((word) => rules.vagueNames.includes(word))) {
      report("names", file, 1, "This name says nothing about what is inside");
    }
    if (!TEXT.test(`/${file}`) || /package-lock\.json$|go\.sum$|\/brand\.css$/.test(file)) {
      continue;
    }
    const text = await readFile(path.join(root, file), "utf8");
    const lines = text.split("\n");
    if (lines.length > rules.fileLines && !file.startsWith("guardrails/")) {
      report("size", file, rules.fileLines, `${lines.length} lines. Split it by what the parts do, at most ${rules.fileLines} each`);
    }
    lines.forEach((line, index) => {
      if (SECRETS.some((secret) => secret.test(line))) {
        report("secrets", file, index + 1, "This looks like a key or password. Keep it in .data or the project's secrets");
      }
    });
  }

  const packages = JSON.parse(await readFile(path.join(root, "frontend", "package.json"), "utf8"));
  for (const [name, version] of Object.entries({ ...packages.dependencies, ...packages.devDependencies })) {
    if (!/^(npm:@?[\w/-]+@)?\d+\.\d+\.\d+$/.test(version)) {
      report("packages", "frontend/package.json", 1, `${name}: write the exact version, so every build is the same`);
    }
  }
  const allowed = (list, name, file) => {
    if (!list.includes(name)) {
      report("packages", file, 1, `${name} makes the app bigger. If nothing here can do it, add it to guardrails/rules.json and say why in README.md`);
    }
  };
  Object.keys(packages.dependencies ?? {}).forEach((name) => allowed(rules.frontendPackages, name, "frontend/package.json"));
  const direct = (await readFile(path.join(root, "backend", "go.mod"), "utf8")).split("\n").filter((line) => /^\s+\S+ v\S+$/.test(line)).map((line) => line.trim().split(" ")[0]);
  direct.forEach((name) => allowed(rules.backendPackages, name, "backend/go.mod"));

  const ignored = existsSync(path.join(root, ".gitignore")) ? (await readFile(path.join(root, ".gitignore"), "utf8")).split("\n") : [];
  for (const name of [".data/", ".env"]) {
    if (!ignored.includes(name)) {
      report("secrets", ".gitignore", 1, `${name} has to be listed, or your data and keys end up in the version history`);
    }
  }
  if (existsSync(path.join(root, ".data")) && (await stat(path.join(root, ".data"))).mode & 0o077) {
    report("secrets", ".data", 1, "Others on this machine can read your data. Run: chmod 700 .data");
  }
  if (existsSync(path.join(root, ".git"))) {
    const { stdout } = await promisify(execFile)("git", ["-C", root, "ls-files", "--", ".data", ".env", "node_modules", "bin"]);
    stdout.split("\n").filter(Boolean).slice(0, 5).forEach((file) => report("secrets", file, 1, "This must not be in the version history. Run: git rm --cached"));
  }
  return findings;
}
