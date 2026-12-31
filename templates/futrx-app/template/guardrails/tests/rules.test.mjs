// Breaks every rule on purpose in a copy of this app and makes sure each one is noticed.
import assert from "node:assert/strict";
import { cp, mkdir, mkdtemp, readFile, rm, symlink, writeFile } from "node:fs/promises";
import { existsSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { after, before, test } from "node:test";

import { check } from "../check.mjs";

const root = path.resolve(import.meta.dirname, "..", "..");
const SKIP = /\/(node_modules|dist|\.data|\.git|bin|\.cache)(\/|$)/;
let copy;

before(async () => {
  copy = await mkdtemp(path.join(os.tmpdir(), "guardrails-"));
  await cp(root, copy, { recursive: true, filter: (file) => !SKIP.test(file.slice(root.length)) });
  await symlink(path.join(root, "frontend", "node_modules"), path.join(copy, "frontend", "node_modules"));
});
after(() => rm(copy, { recursive: true, force: true }));

async function write(name, text) {
  const file = path.join(copy, name);
  await mkdir(path.dirname(file), { recursive: true });
  await writeFile(file, text);
}
const at = (findings, rule, file) => findings.some((finding) => finding.rule === rule && finding.file.startsWith(file));

const M = "backend/internal/modules/bad";
const go = (name, imports, body) => `package ${name}\n\nimport (\n${imports.map((item) => `\t${item.includes(" ") ? item : `"${item}"`}`).join("\n")}\n)\n\n${body}\n`;

test("every backend rule is noticed", async () => {
  await write(`${M}/service/service.go`, go("service", ["app/internal/modules/bad/transport", "database/sql"], 'var x = transport.X\nvar y sql.DB\nvar z = "SELECT 1 "'));
  await write(`${M}/service/util.go`, "package service\n");
  await write(`${M}/service/long.go`, `package service\n${"\n// more".repeat(420)}\n`);
  await write(`${M}/other/other.go`, "package other\n");
  await write(`${M}/transport/transport.go`, go("transport", ["os", "os/exec", "time", "app/internal/modules/notifications/service", "github.com/SherClockHolmes/webpush-go", "github.com/coder/websocket"], 'var X = os.Getenv("X")\nfunc init() { time.Sleep(1); os.Exit(1); exec.Command("ls"); service.New(nil, nil); webpush.GenerateVAPIDKeys(); websocket.Accept(nil, nil, nil) }'));
  await write(`${M}/storage/storage.go`, go("storage", ["database/sql"], 'func Find(db *sql.DB, name string) { db.Query("SELECT * FROM x WHERE name = \'" + name + "\'"); db.Exec("DELETE FROM settings") }'));
  await write("backend/internal/core/config/bad.go", go("config", ["_ \"app/internal/modules/notifications\""], ""));
  const found = await check(copy);
  for (const [rule, file] of [
    ["layers", `${M}/service/service.go`], ["sql", `${M}/service/service.go`], ["names", `${M}/service/util.go`], ["size", `${M}/service/long.go`], ["modules", `${M}/other`], ["modules", M],
    ["environment", `${M}/transport`], ["init", `${M}/transport`], ["timers", `${M}/transport`], ["stopping", `${M}/transport`], ["programs", `${M}/transport`], ["layers", `${M}/transport`], ["push", `${M}/transport`], ["network", `${M}/transport`],
    ["sql", `${M}/storage`], ["tables", `${M}/storage`], ["layers", "backend/internal/core/config/bad.go"]
  ]) {
    assert.ok(at(found, rule, file), `${rule} was not noticed in ${file}`);
  }
  await rm(path.join(copy, M), { recursive: true });
  await rm(path.join(copy, "backend/internal/core/config/bad.go"));
});

test("every frontend rule is noticed", async () => {
  const F = "frontend/src";
  await write(`${F}/modules/bad/ui/bad.tsx`, `import { useState } from "preact/hooks";
import { Bell } from "lucide-react";
import { send } from "#core/transport/request.ts";
import { usePush } from "#modules/notifications/hooks/use-push.ts";
import { about } from "../../../about.ts";
const x: any = [useState, Bell, send, usePush, about];
export const Bad = () => <div onClick={() => confirm("x")}><img src="a" /><button>{String(x)}</button><p style={{ color: "#ff0000" }} dangerouslySetInnerHTML={{ __html: "" }} /></div>;
`);
  await write(`${F}/modules/bad/hooks/use-bad.ts`, 'export const a = () => { fetch("/x"); window.localStorage.clear(); setInterval(() => {}, 5); };\n');
  await write(`${F}/modules/bad/services/one.ts`, 'import { two } from "#modules/bad/services/two.ts";\nexport const one = () => two;\n');
  await write(`${F}/modules/bad/services/two.ts`, 'import { one } from "#modules/bad/services/one.ts";\nexport const two = () => one;\n');
  await write(`${F}/modules/bad/services/BadName.ts`, "export {};\n");
  await write(`${F}/core/state/bad.ts`, 'import { screens } from "../../screens/registry.ts";\nexport { screens };\n');
  await write(`${F}/screens/lost.tsx`, "export default function Lost() { return null; }\n");
  await write(`${F}/core/styles/bad.css`, "a { color: #123456; transition: all 1s; z-index: 99; height: 100vh; font-size: 14px; backdrop-filter: blur(1px); }\nb { backdrop-filter: blur(1px); }\n@keyframes x { to { height: 0; } }\n");
  const found = await check(copy);
  for (const [rule, file] of [
    ["react", "modules/bad/ui"], ["icons", "modules/bad/ui"], ["layers", "modules/bad/ui"], ["types", "modules/bad/ui"], ["access", "modules/bad/ui"], ["messages", "modules/bad/ui"], ["colors", "modules/bad/ui"], ["html", "modules/bad/ui"],
    ["network", "modules/bad/hooks"], ["browser", "modules/bad/hooks"], ["timers", "modules/bad/hooks"], ["cycles", "modules/bad/services"], ["names", "modules/bad/services/BadName.ts"], ["unused", "modules/bad/services/one.ts"],
    ["modules", "modules/bad"], ["layers", "core/state/bad.ts"], ["screens", "screens/lost.tsx"], ["colors", "core/styles/bad.css"], ["motion", "core/styles/bad.css"], ["styles", "core/styles/bad.css"]
  ]) {
    assert.ok(at(found, rule, `${F}/${file}`), `${rule} was not noticed in ${file}`);
  }
  assert.equal(found.filter(({ rule, file }) => rule !== "unused" && file.endsWith("bad.css")).length, 7);
  assert.equal(found.filter(({ rule, file }) => rule === "layers" && file.endsWith("bad.tsx")).length, 4);
});

test("keys, loose versions and new packages are noticed", async () => {
  await write("backend/internal/core/config/key.go", `package config\n\nconst key = "sk-${"a1B2".repeat(8)}"\n`);
  await write(".gitignore", "node_modules/\n");
  const packages = JSON.parse(await readFile(path.join(copy, "frontend/package.json"), "utf8"));
  packages.dependencies.lodash = "^4.0.0";
  await write("frontend/package.json", JSON.stringify(packages));
  const found = await check(copy);
  assert.ok(at(found, "secrets", "backend/internal/core/config/key.go"));
  assert.equal(found.filter(({ file }) => file === ".gitignore").length, 2);
  assert.equal(found.filter(({ rule }) => rule === "packages").length, 2);
});

test("a build that can't be installed is noticed", { skip: !existsSync(path.join(root, "frontend", "dist", "index.html")) && "nothing is built yet" }, async () => {
  const dist = path.join(copy, "frontend", "dist");
  // Copy the contents, since changing a symlink's target would change the actual app.
  await cp(path.join(root, "frontend", "dist"), dist, { recursive: true, dereference: true });
  assert.deepEqual(await check(copy, { built: true }), []);
  const manifest = JSON.parse(await readFile(path.join(dist, "manifest.webmanifest"), "utf8"));
  delete manifest.id;
  manifest.icons = manifest.icons.filter(({ purpose }) => purpose === "any").map((icon) => ({ ...icon, src: icon.src.replace("512", "513") }));
  await writeFile(path.join(dist, "manifest.webmanifest"), JSON.stringify(manifest));
  const page = await readFile(path.join(dist, "index.html"), "utf8");
  await writeFile(path.join(dist, "index.html"), page.replace("viewport-fit=cover", "user-scalable=no").replace(/data:image\/png;base64,[^"]+/, "/icons/linked.png"));
  await writeFile(path.join(dist, "assets", "extra.js"), "x");
  const messages = (await check(copy, { built: true })).map(({ message }) => message).join("\n");
  for (const part of ["id is missing", 'for "maskable"', "picture is missing", "notch", "zoom", "iPhones need an icon", "not kept for offline"]) {
    assert.match(messages, new RegExp(part));
  }
});
