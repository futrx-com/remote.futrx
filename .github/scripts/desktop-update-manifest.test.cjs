const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

const { manifest } = require("./desktop-update-manifest.cjs");

const RELEASE = [
  "Remote_1.2.3_aarch64.app.tar.gz",
  "Remote_1.2.3_x64.app.tar.gz",
  "Remote_1.2.3_x64-setup.exe",
  "Remote_1.2.3_arm64-setup.exe",
  "Remote_1.2.3_x64_en-US.msi",
  "Remote_1.2.3_amd64.AppImage",
  "Remote_1.2.3_aarch64.AppImage",
  "Remote_1.2.3_amd64.deb",
  "Remote_1.2.3_arm64.deb",
  "Remote-1.2.3-1.x86_64.rpm",
  "Remote-1.2.3-1.aarch64.rpm",
];

function folderWith(names) {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), "desktop-update-"));
  for (const name of names) {
    fs.writeFileSync(path.join(folder, name), "");
    fs.writeFileSync(path.join(folder, `${name}.sig`), `signed ${name}\n`);
  }
  return folder;
}

test("each platform and package gets its own file and signature", () => {
  const { version, platforms } = manifest(folderWith(RELEASE), "owner/repo", "1.2.3");

  assert.equal(version, "1.2.3");
  assert.deepEqual(platforms["linux-aarch64-deb"], {
    url: "https://github.com/owner/repo/releases/download/1.2.3/Remote_1.2.3_arm64.deb",
    signature: "signed Remote_1.2.3_arm64.deb",
  });
  assert.deepEqual(platforms["darwin-x86_64"], platforms["darwin-x86_64-app"]);
  assert.equal(platforms["linux-x86_64"], undefined);
  assert.equal(Object.keys(platforms).length, 13);
});

test("a release missing a platform is refused", () => {
  const folder = folderWith(RELEASE.filter((name) => !name.endsWith(".msi")));

  assert.throws(() => manifest(folder, "owner/repo", "1.2.3"), /windows-x86_64-msi/);
});
