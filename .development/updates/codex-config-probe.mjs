// codex-config-probe.mjs starts `codex app-server` with the kinds of -c
// overrides Remote passes (codex/configuration.go and the withcodex
// pairings), reads the configuration back with config/read, and prints
// whether each override took effect. A release that drops -c, or a key
// Remote sets, fails here before any chat does.
//
//   node codex-config-probe.mjs CODEX_BINARY CODEX_HOME
import { spawn } from "node:child_process";
import { mkdirSync } from "node:fs";
import { createInterface } from "node:readline";

const [binary, home] = process.argv.slice(2);
if (!binary || !home) {
  console.error("usage: node codex-config-probe.mjs CODEX_BINARY CODEX_HOME");
  process.exit(2);
}
mkdirSync(home, { recursive: true });

// Each override, and where config/read shows it.
const overrides = [
  ['model="probe-model"', ["model"], "probe-model"],
  ['model_provider="probe"', ["model_provider"], "probe"],
  ["model_context_window=123456", ["model_context_window"], 123456],
  [
    'model_providers.probe.name="Probe"',
    ["model_providers", "probe", "name"],
    "Probe",
  ],
  [
    'model_providers.probe.base_url="http://127.0.0.1:9/v1"',
    ["model_providers", "probe", "base_url"],
    "http://127.0.0.1:9/v1",
  ],
  [
    'model_providers.probe.env_key="PROBE_KEY"',
    ["model_providers", "probe", "env_key"],
    "PROBE_KEY",
  ],
  [
    'model_providers.probe.wire_api="responses"',
    ["model_providers", "probe", "wire_api"],
    "responses",
  ],
  [
    "model_providers.probe.requires_openai_auth=true",
    ["model_providers", "probe", "requires_openai_auth"],
    true,
  ],
  ["features.shell_tool=false", ["features", "shell_tool"], false],
  ["features.unified_exec=false", ["features", "unified_exec"], false],
  ["features.apps=false", ["features", "apps"], false],
  ["features.hooks=false", ["features", "hooks"], false],
  ["features.multi_agent=false", ["features", "multi_agent"], false],
  ['web_search="disabled"', ["web_search"], "disabled"],
];

const args = [
  "app-server",
  ...overrides.flatMap(([override]) => ["-c", override]),
];
const child = spawn(binary, args, {
  env: { ...process.env, CODEX_HOME: home, PROBE_KEY: "probe" },
  stdio: ["pipe", "pipe", "ignore"],
});
const pending = new Map();
createInterface({ input: child.stdout }).on("line", (line) => {
  let message;
  try {
    message = JSON.parse(line);
  } catch {
    return;
  }
  const resolve = pending.get(message.id);
  if (resolve) {
    pending.delete(message.id);
    resolve(message);
  }
});
const call = (id, method, params) =>
  new Promise((resolve, reject) => {
    pending.set(id, resolve);
    child.stdin.write(JSON.stringify({ id, method, params }) + "\n");
    setTimeout(
      () => reject(new Error(`${method}: no reply in 30 s`)),
      30_000,
    ).unref();
  });

try {
  await call(1, "initialize", {
    clientInfo: { name: "remote-cli-diff", title: "Remote", version: "1" },
  });
  child.stdin.write(
    JSON.stringify({ method: "initialized", params: {} }) + "\n",
  );
  const reply = await call(2, "config/read", {});
  if (reply.error)
    throw new Error(`config/read: ${JSON.stringify(reply.error)}`);
  const config = reply.result?.config ?? {};
  const missed = overrides.filter(
    ([, path, want]) =>
      path.reduce((value, key) => value?.[key], config) !== want,
  );
  console.log(
    missed.length === 0
      ? `all ${overrides.length} overrides applied`
      : `! ${missed.length} of ${overrides.length} overrides NOT applied: ${missed.map(([override]) => override).join(", ")}`,
  );
} catch (error) {
  console.log(`! probe failed: ${error.message}`);
  process.exitCode = 1;
} finally {
  child.kill();
}
