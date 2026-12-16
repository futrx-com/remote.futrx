import { test } from "node:test";
import assert from "node:assert/strict";
import { changes, flags } from "./launch-flags.mjs";

test("preserves aliases and excludes wrapped descriptions and commands", () => {
  assert.deepEqual(
    flags(
      "Commands:\n  login\nOptions:\n  -p, --print <text>   example --other\n          --not-a-flag\n      --listen <URL>\n  --allowedTools, --allowed-tools <tools...>\nCommands:\n  --ignored",
    ),
    ["--allowed-tools", "--allowedTools", "--listen", "--print", "-p"],
  );
});
test("compares agy and ignores descriptions", () => {
  assert.deepEqual(
    changes(
      "Usage of agy:\n  --print    hello\n  -i   short\nAvailable subcommands:\n  --other",
      "  --print   bye\n  --timeout  limit",
    ),
    { added: ["--timeout"], removed: ["-i"] },
  );
});
test("failed help is never mistaken for an empty set", () =>
  assert.throws(() => flags("command not found")));
