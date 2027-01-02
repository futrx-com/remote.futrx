// Writes latest.json, which the desktop app reads to update itself, from the
// signed files of a release.
//
// Usage: node desktop-update-manifest.cjs <folder> <owner/repository> <tag>

const fs = require("node:fs");
const path = require("node:path");

// The updater asks for {os}-{arch}-{package}, then for {os}-{arch}. Linux and
// Windows get no {os}-{arch} entry, so that one kind of package is never
// replaced by another.
const FILES = [
  [/_aarch64\.app\.tar\.gz$/, ["darwin-aarch64-app", "darwin-aarch64"]],
  [/_x64\.app\.tar\.gz$/, ["darwin-x86_64-app", "darwin-x86_64"]],
  [/_x64-setup\.exe$/, ["windows-x86_64-nsis"]],
  [/_arm64-setup\.exe$/, ["windows-aarch64-nsis"]],
  [/_x64_.*\.msi$/, ["windows-x86_64-msi"]],
  [/_amd64\.AppImage$/, ["linux-x86_64-appimage"]],
  [/_aarch64\.AppImage$/, ["linux-aarch64-appimage"]],
  [/_amd64\.deb$/, ["linux-x86_64-deb"]],
  [/_arm64\.deb$/, ["linux-aarch64-deb"]],
  [/\.x86_64\.rpm$/, ["linux-x86_64-rpm"]],
  [/\.aarch64\.rpm$/, ["linux-aarch64-rpm"]],
];

function manifest(folder, repository, tag, now = new Date()) {
  const names = fs.readdirSync(folder);
  const platforms = {};
  for (const [pattern, targets] of FILES) {
    const name = names.find((candidate) => pattern.test(candidate));
    if (!name) throw new Error(`no file for ${targets[0]}`);
    const signature = fs.readFileSync(path.join(folder, `${name}.sig`), "utf8").trim();
    const url = `https://github.com/${repository}/releases/download/${tag}/${encodeURIComponent(name)}`;
    for (const target of targets) platforms[target] = { url, signature };
  }
  return { version: tag, pub_date: now.toISOString(), platforms };
}

module.exports = { manifest };

if (require.main === module) {
  const [folder, repository, tag] = process.argv.slice(2);
  process.stdout.write(`${JSON.stringify(manifest(folder, repository, tag), null, 2)}\n`);
}
