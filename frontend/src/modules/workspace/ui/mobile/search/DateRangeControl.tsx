import { Button, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import {
  DATE_FIELD_OPTIONS,
  DATE_PRESET_OPTIONS,
} from "@/modules/workspace/constants/search";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch";
import { FilterSection } from "@/modules/workspace/ui/mobile/search/FilterSection";

function Choice({
  label,
  selected,
  onSelect,
  count,
}: {
  label: string;
  selected: boolean;
  onSelect: () => void;
  count?: number;
}) {
  return (
    <Button
      onClick={onSelect}
      accessibilityState={{ selected }}
      className={`flex min-h-9 items-center gap-2 rounded-control px-2 text-xs ${selected ? "bg-accent-blue/[0.12] text-accent-blue" : "text-ink-200"}`}
    >
      <Span className="flex-1">{label}</Span>
      {count !== undefined && <Span className="text-ink-400">{count}</Span>}
      {selected && <Ico name="Check" className="h-3.5 w-3.5" />}
    </Button>
  );
}

/** The date field, a preset and, for a custom range, its two dates. */
export function DateRangeControl({ search }: { search: WorkspaceSearch }) {
  const date = search.filters.date;
  return (
    <FilterSection
      title="Date"
      initiallyOpen
      count={Number(search.dateView.active)}
      clear={search.clearDate}
    >
      {DATE_FIELD_OPTIONS.map(({ value, label }) => (
        <Choice
          key={value}
          label={label}
          selected={date.field === value}
          onSelect={() => search.setDateFilter({ ...date, field: value })}
        />
      ))}
      {DATE_PRESET_OPTIONS.map(({ value, label }) => (
        <Choice
          key={value}
          label={label}
          selected={date.preset === value}
          onSelect={() => search.setDateFilter({ ...date, preset: value })}
        />
      ))}
      {date.preset === "custom" &&
        (["from", "to"] as const).map((key) => (
          <Input
            key={key}
            value={date[key] ?? ""}
            placeholder={key === "from" ? "From YYYY-MM-DD" : "To YYYY-MM-DD"}
            accessibilityLabel={key === "from" ? "Start date" : "End date"}
            maxLength={10}
            onChangeText={(text) =>
              search.setDateFilter({ ...date, [key]: text })
            }
            className="min-h-9 rounded-control border border-line bg-canvas text-xs text-ink-100"
            style={{ paddingHorizontal: 8 }}
          />
        ))}
    </FilterSection>
  );
}
