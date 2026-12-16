import assert from "node:assert/strict";
import { test } from "vitest";
import { tableDataService as service } from "@/modules/chat/services/web/tableDataService.web.ts";

test("detects numeric columns through Markdown, currency, and blanks", () => {
  const rows = [
    ["Alpha", "**1,200**", "$4.50", "v2"],
    ["Beta", "—", "$12", "v10"],
  ];
  assert.deepEqual(service.numericColumns(["a", "b", "c", "d"], rows), [
    false,
    true,
    true,
    false,
  ]);
});

test("compares mixed units on one scale", () => {
  const rows = [["2s"], ["900ms"], ["1.5min"]];
  assert.deepEqual(service.sortedOrder(rows, 0, "ascending", true), [1, 0, 2]);
});

test("keeps blank cells last in both directions", () => {
  const rows = [["-"], ["3"], ["-5"]];
  assert.deepEqual(service.sortedOrder(rows, 0, "ascending", true), [2, 1, 0]);
  assert.deepEqual(service.sortedOrder(rows, 0, "descending", true), [1, 2, 0]);
});

test("sorts text naturally", () => {
  assert.deepEqual(
    service.sortedOrder([["v10"], ["v2"]], 0, "ascending", false),
    [1, 0],
  );
});

test("copies as spreadsheet cells without live formulas", () => {
  assert.equal(
    service.toTsv(
      ["name", "value"],
      [
        ["`=HYPERLINK(1)`", "-5%"],
        ["+cmd", "a\tb"],
      ],
    ),
    "name\tvalue\n'=HYPERLINK(1)\t-5%\n'+cmd\ta b",
  );
});

test("exports an HTML table with escaped cells and spreadsheet-safe text", () => {
  assert.equal(
    service.toHtml(["**Name**", "Value"], [["<img>&", "=2+2"], ["Missing"]]),
    "<table><thead><tr><th>Name</th><th>Value</th></tr></thead><tbody><tr><td>&lt;img&gt;&amp;</td><td>'=2+2</td></tr><tr><td>Missing</td><td></td></tr></tbody></table>",
  );
});

test("copies Markdown table source and escapes literal pipes", () => {
  assert.equal(
    service.toMarkdown(["**Name**", "Value"], [["A | B", "1"], ["C \\| D"]]),
    "| **Name** | Value |\n| --- | --- |\n| A \\| B | 1 |\n| C \\| D |  |",
  );
});
