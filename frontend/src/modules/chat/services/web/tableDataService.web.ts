import type { TableSortDirection } from "@/modules/chat/models/web/tableData.web.ts";

// What a Markdown table's cells mean: which columns are numbers, how rows sort,
// and what a copy of the table pastes as.

const numberPattern =
  /^([~≈<>]=?)?\s*([-+−])?\s*[$€£]?\s*(\d{1,3}(?:,\d{3})+|\d+)(\.\d+)?\s*(%|[kKMB]|ms|s|min|h|[KMGT]i?B|B\/s|x|×)?$/;

// Units that share a column must compare on one scale ("900ms" < "2s").
const unitScale: Record<string, number> = {
  k: 1e3,
  K: 1e3,
  M: 1e6,
  B: 1e9,
  ms: 1e-3,
  s: 1,
  min: 60,
  h: 3600,
  KB: 1e3,
  MB: 1e6,
  GB: 1e9,
  TB: 1e12,
  KiB: 1024,
  MiB: 1024 ** 2,
  GiB: 1024 ** 3,
  TiB: 1024 ** 4,
};

const blankCells = new Set(["", "-", "–", "—", "n/a", "N/A"]);

class TableDataService {
  /** A cell as it reads on screen, without its inline Markdown. */
  plainText(cell: string): string {
    return cell
      .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
      .replace(/(\*\*|__|~~|`)/g, "")
      .replace(/(^|\s)[*_]([^*_]+)[*_](?=\s|$|[.,;:])/g, "$1$2")
      .trim();
  }

  numericValue(cell: string): number | null {
    const match = this.plainText(cell).match(numberPattern);
    if (!match) return null;
    const [, , sign, whole, fraction = "", unit = ""] = match;
    const value =
      Number(whole.replaceAll(",", "") + fraction) * (unitScale[unit] ?? 1);
    return sign === "-" || sign === "−" ? -value : value;
  }

  /** True per column when every filled cell in it is a number. */
  numericColumns(header: string[], rows: string[][]): boolean[] {
    return header.map((_, column) => {
      const filled = rows
        .map((row) => this.plainText(row[column] ?? ""))
        .filter((value) => !blankCells.has(value));
      return (
        filled.length > 0 &&
        filled.every((value) => this.numericValue(value) !== null)
      );
    });
  }

  /** Row order for a sort, as indexes, so the rendered rows keep their keys.
   *  Blank cells stay at the bottom in both directions. */
  sortedOrder(
    rows: string[][],
    column: number,
    direction: TableSortDirection,
    numeric: boolean,
  ): number[] {
    const flip = direction === "ascending" ? 1 : -1;
    const values = rows.map((row) => this.plainText(row[column] ?? ""));
    return rows
      .map((_, index) => index)
      .sort((left, right) => {
        const leftBlank = blankCells.has(values[left]);
        const rightBlank = blankCells.has(values[right]);
        if (leftBlank || rightBlank)
          return Number(leftBlank) - Number(rightBlank) || left - right;
        const compared = numeric
          ? this.numericValue(values[left])! - this.numericValue(values[right])!
          : values[left].localeCompare(values[right], undefined, {
              numeric: true,
              sensitivity: "base",
            });
        return compared * flip || left - right;
      });
  }

  /** Tab-separated text, which pastes into a spreadsheet as cells. Agent output
   *  is untrusted, so anything a spreadsheet would run as a formula is quoted. */
  toTsv(header: string[], rows: string[][]): string {
    return [header, ...rows]
      .map((row) => row.map((cell) => this.spreadsheetSafe(cell)).join("\t"))
      .join("\n");
  }

  /** Markdown source in the same column and row order as the visible table. */
  toMarkdown(header: string[], rows: string[][]): string {
    function formatRow(row: string[]): string {
      const cells = header.map((_, column) =>
        (row[column] ?? "")
          .trim()
          .replace(/[\r\n]+/g, " ")
          .replace(
            /(\\*)\|/g,
            (_, slashes: string) =>
              slashes + (slashes.length % 2 === 0 ? "\\|" : "|"),
          ),
      );
      return "| " + cells.join(" | ") + " |";
    }

    return [header, header.map(() => "---"), ...rows].map(formatRow).join("\n");
  }

  /** HTML clipboard representation for editors that accept rich tables. */
  toHtml(header: string[], rows: string[][]): string {
    const rowHtml = (row: string[], tag: "th" | "td") =>
      "<tr>" +
      header
        .map((_, column) => {
          const value = this.spreadsheetSafe(row[column] ?? "")
            .replaceAll("&", "&amp;")
            .replaceAll("<", "&lt;")
            .replaceAll(">", "&gt;");
          return `<${tag}>${value}</${tag}>`;
        })
        .join("") +
      "</tr>";

    return `<table><thead>${rowHtml(header, "th")}</thead><tbody>${rows
      .map((row) => rowHtml(row, "td"))
      .join("")}</tbody></table>`;
  }

  private spreadsheetSafe(cell: string): string {
    const value = this.plainText(cell).replace(/[\t\r\n]+/g, " ");
    const formula =
      /^[=@]/.test(value) ||
      (/^[+-]/.test(value) &&
        this.numericValue(value) === null &&
        !blankCells.has(value));
    return formula ? `'${value}` : value;
  }
}

export const tableDataService = new TableDataService();
