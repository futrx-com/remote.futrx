import { useState } from "react";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { FACET_INLINE_FILTER_THRESHOLD } from "@/modules/workspace/constants/search";
import type { FilterControl } from "@/modules/workspace/hooks/useWorkspaceSearch";
import type { FacetView } from "@/modules/workspace/models/search";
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

export function MultiSelectList({
  facet,
  search,
}: {
  facet: FacetView;
  search: FilterControl;
}) {
  const [query, setQuery] = useState("");
  const term = query.trim().toLowerCase();
  const options = facet.options.filter(({ label, hint }) =>
    `${label} ${hint ?? ""}`.toLowerCase().includes(term),
  );
  return (
    <FilterSection
      title={facet.label}
      initiallyOpen={facet.id === "project"}
      count={facet.selected.length}
      clear={() => search.clearFacet(facet.id)}
    >
      {facet.options.length > FACET_INLINE_FILTER_THRESHOLD && (
        <Input
          placeholder={`Filter ${facet.label.toLowerCase()}`}
          accessibilityLabel={`Filter ${facet.label.toLowerCase()}`}
          value={query}
          onChangeText={setQuery}
          className="min-h-9 rounded-control border border-line bg-canvas text-xs text-ink-100"
          style={{ paddingHorizontal: 8 }}
        />
      )}
      {options.length > 1 && (
        <Button
          onClick={() =>
            search.setFacetValues(facet.id, [
              ...new Set([
                ...facet.selected,
                ...options.map(({ value }) => value),
              ]),
            ])
          }
          className="self-start px-2 py-2 text-xs text-accent-blue"
        >
          Select all
        </Button>
      )}
      {options.map((option) => (
        <Choice
          key={option.value}
          label={option.label}
          selected={facet.selected.includes(option.value)}
          count={facet.counts.get(option.value)}
          onSelect={() => search.toggleFacetValue(facet.id, option.value)}
        />
      ))}
      {!options.length && (
        <Span className="px-2 py-1 text-xs text-ink-400">
          {term ? "No matches" : facet.emptyHint}
        </Span>
      )}
    </FilterSection>
  );
}
