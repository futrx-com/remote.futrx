import assert from "node:assert/strict";
import { test } from "node:test";

import { find } from "#modules/zz-items/services/find.ts";

const sample = (title: string, details = "") => ({ id: title, title, details, createdAt: "", updatedAt: "" });
const list = [sample("Crème brûlée", "with sugar"), sample("Tea"), sample("Coffee", "no SUGAR")];
const titles = (words: string) => find(list, words).map((item) => item.title);

test("finds every word, whatever the capitals and accents", () => {
  assert.deepEqual(titles("sugar"), ["Crème brûlée", "Coffee"]);
  assert.deepEqual(titles("BRULEE sug"), ["Crème brûlée"]);
  assert.deepEqual(titles("tea sugar"), []);
  assert.equal(titles("  ").length, 3);
});
