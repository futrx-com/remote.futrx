import assert from "node:assert/strict";
import { test } from "vitest";
import { findImageSyntaxAt } from "@/modules/chat/services/web/extractImageSyntax.web.ts";

test("reads an image at the requested offset", () => {
  const syntax = "![alt text](/path/to/x.png)";
  const text = `Look ${syntax} here`;
  assert.deepEqual(findImageSyntaxAt(text, 5), {
    start: 5,
    end: 5 + syntax.length,
    alt: "alt text",
    src: "/path/to/x.png",
  });
});

test("rejects malformed or absent image syntax", () => {
  for (const text of [
    "![alt without closing",
    "![alt]src",
    "![alt]()",
    "! ok",
  ]) {
    assert.equal(findImageSyntaxAt(text, 0), null, text);
  }
  assert.equal(findImageSyntaxAt("Look ![alt](src.png)", 0), null);
});
