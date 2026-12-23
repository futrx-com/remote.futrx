import { Modal, ScrollView } from "react-native";
import { SafeArea } from "@/core/ui/mobile/SafeArea.tsx";
import { useBidi } from "@/modules/chat/hooks/useBidi.ts";
import { useTableData } from "@/modules/chat/hooks/useTableData.ts";
import { type ReactNode } from "react";
import { useMemo, useState } from "react";
import {
  ChevronDown,
  Code,
  Maximize,
  Minimize,
} from "@/core/ui/mobile/icons.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { CopyButton } from "@/modules/chat/ui/mobile/messages/CopyButton.tsx";

/** A row-number column only needs to be as wide as its numbers. */
const ordinalHeaders = /^(#|no\.?)$/i;

import type { TableSortDirection } from "@/modules/chat/models/tableData.ts";

interface Sort {
  column: number;
  direction: TableSortDirection;
}

/** Wide enough for its longest cell, as the browser sizes a table column. */
function columnWidth(
  column: number,
  header: string[],
  rows: string[][],
  numeric: boolean,
) {
  const longest = Math.max(
    header[column]?.length ?? 0,
    ...rows.map((row) => Math.min(row[column]?.length ?? 0, 40)),
  );
  if (ordinalHeaders.test(header[column]?.trim() ?? "")) return 56;
  return Math.max(numeric ? 72 : 96, Math.min(longest * 7.5 + 28, 320));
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
  renderCell: (cell: string, key: string, isRtl: boolean) => ReactNode;
}) {
  const { getTextAlignClass, isRtlText } = useBidi();
  const { tableDataService } = useTableData();
  const [sort, setSort] = useState<Sort | null>(null);
  const [expanded, setExpanded] = useState(false);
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
  const widths = useMemo(
    () =>
      header.map((_, column) =>
        columnWidth(column, header, rows, numeric[column]),
      ),
    [header, rows, numeric],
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
    <Div
      className={`overflow-hidden rounded-[10px] border border-line ${expanded ? "m-4 flex-1 bg-surface" : "my-4 max-w-full"}`}
    >
      <Div className="min-h-9 flex-none flex-row items-center justify-between gap-3 border-b border-line py-1 pl-3.5 pr-1.5">
        <Span className="text-[11.5px] tabular-nums text-ink-400">
          {rows.length} {rows.length === 1 ? "row" : "rows"} · {header.length}{" "}
          columns
        </Span>
        <Div className="flex-row items-center">
          <CopyButton
            label="Copy table"
            text={() =>
              tableDataService.toTsv(
                header,
                order.map((index) => rows[index]),
              )
            }
          />
          <CopyButton
            label="Copy table as Markdown"
            icon={<IcoOf as={Code} className="h-3.5 w-3.5" />}
            text={() =>
              tableDataService.toMarkdown(
                header,
                order.map((index) => rows[index]),
              )
            }
          />
          <Button
            onClick={() => setExpanded((current) => !current)}
            className="h-10 w-10 items-center justify-center rounded-lg text-ink-400"
            label={expanded ? "Exit full view" : "Expand table"}
            accessibilityState={{ selected: expanded }}
          >
            <IcoOf
              as={expanded ? Minimize : Maximize}
              className="h-3.5 w-3.5"
            />
          </Button>
        </Div>
      </Div>
      <ScrollView horizontal nestedScrollEnabled>
        <ScrollView
          nestedScrollEnabled
          style={{ maxHeight: expanded ? undefined : 480 }}
        >
          <Div className="flex-row border-b border-line bg-canvas">
            {header.map((cell, column) => {
              const isRtl = isRtlText(cell);
              const content = (
                <Span className="text-xs font-semibold text-ink-300">
                  {renderCell(cell, `h-${column}`, isRtl)}
                </Span>
              );
              return (
                <Div
                  key={column}
                  style={{ width: widths[column] }}
                  className={getTextAlignClass(cell)}
                >
                  {canSort ? (
                    <Button
                      className={`flex-row items-center gap-1 px-3.5 py-2 ${numeric[column] ? "justify-end" : ""}`}
                      onClick={() => cycle(column)}
                      label="Sort column"
                    >
                      {content}
                      {sort?.column === column && (
                        <IcoOf
                          as={ChevronDown}
                          className={`h-3 w-3 flex-none ${sort.direction === "ascending" ? "rotate-180" : ""}`}
                        />
                      )}
                    </Button>
                  ) : (
                    <Div
                      className={`flex-row items-center gap-1 px-3.5 py-2 ${numeric[column] ? "justify-end" : ""}`}
                    >
                      {content}
                    </Div>
                  )}
                </Div>
              );
            })}
          </Div>
          {order.map((rowIndex, position) => (
            <Div
              key={rowIndex}
              className={`flex-row ${position < order.length - 1 ? "border-b border-line" : ""}`}
            >
              {rows[rowIndex].map((cell, column) => {
                const isRtl = isRtlText(cell);
                return (
                  <Div
                    key={column}
                    style={{ width: widths[column] }}
                    className="px-3.5 py-2.5"
                  >
                    <Span
                      className={`text-[13.5px] ${column === 0 ? "font-medium text-ink-50" : "text-ink-100"} ${
                        numeric[column]
                          ? "text-right tabular-nums"
                          : getTextAlignClass(cell)
                      }`}
                    >
                      {renderCell(cell, `r-${rowIndex}-${column}`, isRtl)}
                    </Span>
                  </Div>
                );
              })}
            </Div>
          ))}
        </ScrollView>
      </ScrollView>
    </Div>
  );

  if (!expanded) return table;
  return (
    <Modal
      transparent
      animationType="fade"
      onRequestClose={() => setExpanded(false)}
    >
      <SafeArea className="flex-1 bg-black/60">{table}</SafeArea>
    </Modal>
  );
}
