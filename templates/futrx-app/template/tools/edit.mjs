// Adds lines to files at their "futrx:" markers. The tools that make modules and options share this.
import { cp, readFile, readdir, rename, writeFile } from "node:fs/promises";
import path from "node:path";

// Puts lines above a marker. Adding the same line again changes nothing.
export async function addAt(file, marker, lines) {
  const rows = (await readFile(file, "utf8")).split("\n");
  const at = rows.findIndex((row) => new RegExp(`futrx:${marker}(?![a-z-])`).test(row));
  if (at < 0) {
    throw new Error(`${file} has lost its marker "futrx:${marker}". Put that comment back where new ones belong.`);
  }
  const indent = rows[at].match(/^\s*/)[0];
  const present = new Set(rows.map((row) => row.trim()));
  rows.splice(at, 0, ...[lines].flat().filter((line) => !present.has(line.trim())).map((line) => indent + line));
  await writeFile(file, rows.join("\n"));
}

export const addIcon = (root, icon) => addAt(path.join(root, "frontend", "src", "core", "ui", "icon-list.ts"), "icons", `${icon},`);

// Copies a folder and replaces words in its text and file names. The new folder must not exist yet.
export async function copyWith(from, to, words) {
  const replace = (text) => words.reduce((result, [word, value]) => result.replaceAll(word, value), text);
  await cp(from, to, { recursive: true, errorOnExist: true, force: false });
  for (const entry of await readdir(to, { recursive: true, withFileTypes: true })) {
    if (entry.isFile()) {
      const file = path.join(entry.parentPath, entry.name);
      await writeFile(file, replace(await readFile(file, "utf8")));
      await rename(file, path.join(entry.parentPath, replace(entry.name)));
    }
  }
}

export async function changeJson(file, change) {
  const value = JSON.parse(await readFile(file, "utf8"));
  change(value);
  await writeFile(file, `${JSON.stringify(value, null, 2)}\n`);
}

// "folder-plus" on lucide.dev is FolderPlus in the code.
export const iconName = (name) => name.split("-").map((part) => part.charAt(0).toUpperCase() + part.slice(1)).join("");
