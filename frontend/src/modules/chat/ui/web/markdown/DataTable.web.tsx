import { createPortal } from "preact/compat";
import { SafeArea } from "@/core/ui/web/SafeArea.web.tsx";
import { useBidi } from "@/modules/chat/hooks/web/useBidi.web.ts";
import { useTableData } from "@/modules/chat/hooks/web/useTableData.web.ts";
import type { ComponentChildren } from "preact";
import { useMemo, useState } from "preact/hooks";
import { useDismissShortcut } from "@/core/hooks/web/useDismissShortcut.web.ts";
import {
  ChevronDown,
  Code,
  Maximize,
  Minimize,
} from "@/core/ui/web/icons.web.tsx";
import { CopyButton } from "@/modules/chat/ui/web/messages/CopyButton.web.tsx";

/** A row-number column only needs to be as wide as its numbers. */
const ordinalHeaders = /^(#|no\.?)$/i;

import type { TableSortDirection } from "@/modules/chat/models/web/tableData.web.ts";

interface Sort {
  column: number;
  direction: TableSortDirection;
}

/**
 * A reply's table as something to work with: sortable columns, numbers that
 * line up, a header that stays put, a spreadsheet-ready copy, and a full-window
 * view for the wide ones.
 */
export function DataTable({
  header,
  rows,
  sortable,
  renderCell,
}: {
  header: string[];
  rows: string[][];
  /** Off while the table is still streaming in. */
  sortable: boolean;
  renderCell: (cell: string, key: string, isRtl: boolean) => ComponentChildren;
}) {
  const { getTextAlignClass, isRtlText } = useBidi();
  const { tableDataService } = useTableData();
  const [sort, setSort] = useState<Sort | null>(null);
  const [expanded, setExpanded] = useState(false);
  useDismissShortcut(() => setExpanded(false), { enabled: expanded });
  const numeric = useMemo(
    () => tableDataService.numericColumns(header, rows),
    [header, rows],
  );
  const order = useMemo(
    () =>
      sort
        ? tableDataService.sortedOrder(
            rows,
            sort.column,
            sort.direction,
            numeric[sort.column],
          )
        : rows.map((_, index) => index),
    [rows, sort, numeric],
  );
  const canSort = sortable && rows.length > 1;

  // Ascending, then descending, then back to the order the agent wrote.
  function cycle(column: number) {
    setSort((current) => {
      if (current?.column !== column) return { column, direction: "ascending" };
      return current.direction === "ascending"
        ? { column, direction: "descending" }
        : null;
    });
  }

  const table = (
    <div class="data-table" data-expanded={expanded ? "true" : "false"}>
      <div class="data-table-bar" data-find-skip>
        <span>
          {rows.length} {rows.length === 1 ? "row" : "rows"} · {header.length}{" "}
          columns
        </span>
        <span class="flex items-center">
          <CopyButton
            label="Copy table"
            text={() =>
              tableDataService.toTsv(
                header,
                order.map((index) => rows[index]),
              )
            }
            html={() =>
              tableDataService.toHtml(
                header,
                order.map((index) => rows[index]),
              )
            }
          />
          <CopyButton
            label="Copy table as Markdown"
            icon={<Code class="h-3.5 w-3.5" aria-hidden="true" />}
            text={() =>
              tableDataService.toMarkdown(
                header,
                order.map((index) => rows[index]),
              )
            }
          />
          <button
            type="button"
            onClick={() => setExpanded((current) => !current)}
            class="pressable grid size-7 max-md:size-10 place-items-center rounded-lg text-ink-400 hover:bg-tint-strong hover:text-ink-50"
            aria-label={expanded ? "Exit full view" : "Expand table"}
            aria-pressed={expanded}
            title={expanded ? "Exit full view" : "Expand table"}
          >
            {expanded ? (
              <Minimize class="h-3.5 w-3.5" />
            ) : (
              <Maximize class="h-3.5 w-3.5" />
            )}
          </button>
        </span>
      </div>
      <div class="data-table-scroll touch-scroll scrollbar-thin">
        <table class="md-table">
          <thead>
            <tr>
              {header.map((cell, column) => {
                const isRtl = isRtlText(cell);
                const content = (
                  <span>{renderCell(cell, `h-${column}`, isRtl)}</span>
                );
                return (
                  <th
                    key={column}
                    scope="col"
                    dir={isRtl ? "rtl" : "ltr"}
                    data-numeric={numeric[column] ? "true" : undefined}
                    data-ordinal={
                      ordinalHeaders.test(cell.trim()) ? "true" : undefined
                    }
                    aria-sort={
                      sort?.column === column ? sort.direction : undefined
                    }
                    class={getTextAlignClass(cell)}
                  >
                    {canSort ? (
                      <button
                        type="button"
                        class="data-table-head"
                        onClick={() => cycle(column)}
                        title="Sort column"
                      >
                        {content}
                        <ChevronDown
                          class="data-table-sort h-3 w-3 flex-none"
                          aria-hidden="true"
                        />
                      </button>
                    ) : (
                      <span class="data-table-head">{content}</span>
                    )}
                  </th>
                );
              })}
            </tr>
          </thead>
          <tbody>
            {order.map((rowIndex) => (
              <tr key={rowIndex}>
                {rows[rowIndex].map((cell, column) => {
                  const isRtl = isRtlText(cell);
                  return (
                    <td
                      key={column}
                      dir={isRtl ? "rtl" : "ltr"}
                      data-numeric={numeric[column] ? "true" : undefined}
                      class={
                        numeric[column] ? undefined : getTextAlignClass(cell)
                      }
                    >
                      {renderCell(cell, `r-${rowIndex}-${column}`, isRtl)}
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );

  if (!expanded) return table;
  return createPortal(
    <SafeArea
      class="data-table-backdrop modal-backdrop-fade"
      role="dialog"
      aria-modal="true"
      aria-label="Expanded table"
      onClick={(event) => {
        if (event.target === event.currentTarget) setExpanded(false);
      }}
    >
      {table}
    </SafeArea>,
    document.body,
  );
}
