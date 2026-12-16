import assert from "node:assert/strict";
import { test } from "vitest";
import { foldText } from "@/core/services/web/textFoldService.web.ts";

test("folding preserves length so highlight spans stay aligned", () => {
  assert.equal(foldText("Café Ünicode").length, "Café Ünicode".length);
  assert.equal(foldText("Café"), "cafe");
  // Scripts with their own casing, marks, or none of either keep their length,
  // including the locale cases where lowercasing alone would not.
  for (const sample of [
    "İstanbul",
    "مُحَمَّد",
    "Привет ЖУРНАЛ",
    "工作区 · 検索",
    "🚀 ship",
  ]) {
    assert.equal(foldText(sample).length, sample.length, sample);
  }
});

test("folding settles Arabic spelling variants and digits", () => {
  // Hamza carriers via NFD, alef maksura/teh marbuta via the equivalence table.
  assert.equal(foldText("أحمد"), foldText("احمد"));
  assert.equal(foldText("مدرسة"), foldText("مدرسه"));
  assert.equal(foldText("علي"), foldText("على"));
  assert.equal(foldText("٥٧"), "57");
});
