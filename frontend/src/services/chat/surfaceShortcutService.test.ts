import assert from "node:assert/strict";
import test from "node:test";
import { surfaceShortcutService } from "./surfaceShortcutService.ts";

test("gives every surface its own letter", () => {
  const keys = surfaceShortcutService.assign([
    { id: "browser", label: "Browser" }, { id: "files", label: "Files" },
    { id: "fonts", label: "Fonts" }, { id: "x", label: "123" },
  ]);
  assert.deepEqual([...keys], [["browser", "B"], ["files", "F"], ["fonts", "O"]]);
});
