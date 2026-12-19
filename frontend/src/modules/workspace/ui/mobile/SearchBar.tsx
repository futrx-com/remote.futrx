import { useRef, useState } from "react";
import { View, type TextInput } from "react-native";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch";
import { FilterPanel } from "./FilterPanel";

export function SearchBar({ search }: { search: WorkspaceSearch }) {
  const [anchor, setAnchor] = useState<{
    left: number;
    top: number;
    width: number;
  }>();
  const anchorRef = useRef<View>(null);
  const filtersOpen = !!anchor;
  const inputRef = useRef<TextInput>(null);
  const chips = search.facetViews.flatMap((facet) =>
    facet.selected.map((value) => ({
      key: `${facet.id}:${value}`,
      label:
        facet.options.find((option) => option.value === value)?.label ?? value,
      remove: () => search.toggleFacetValue(facet.id, value),
    })),
  );
  if (search.dateView.active)
    chips.push({
      key: "date",
      label: search.dateView.label,
      remove: search.clearDate,
    });

  return (
    <View ref={anchorRef} collapsable={false}>
      <Div className="flex h-10 max-md:h-12 items-center rounded-xl border border-line-strong bg-canvas pl-2.5 pr-1">
        <Div className="flex h-full min-w-0 flex-1 items-center gap-2.5">
          <Ico name="Search" className="h-[17px] w-[17px] text-ink-300" />
          <Input
            ref={inputRef}
            value={search.query}
            onChangeText={search.setQuery}
            placeholder="Search"
            accessibilityLabel="Search chats and projects"
            autoCorrect={false}
            spellCheck={false}
            autoCapitalize="none"
            className="min-w-0 flex-1 text-sm max-md:text-base text-ink-100"
          />
        </Div>
        {!!search.query && (
          <Button
            onClick={() => {
              search.setQuery("");
              inputRef.current?.focus();
            }}
            label="Clear search"
            className="grid h-7 w-7 max-md:h-11 max-md:w-11 place-items-center rounded text-ink-400"
          >
            <Ico name="X" className="h-3.5 w-3.5" />
          </Button>
        )}
        <Div className="mx-1 h-4 w-px bg-line-strong" />
        <Button
          onClick={() => {
            inputRef.current?.blur();
            anchorRef.current?.measureInWindow((left, top, width, height) =>
              setAnchor({ left, top: top + height + 6, width }),
            );
          }}
          label="Filters"
          accessibilityState={{ expanded: filtersOpen }}
          className={`grid h-8 w-8 max-md:h-11 max-md:w-11 place-items-center rounded-lg ${filtersOpen || search.hasActiveFilters ? "bg-accent-blue/[0.16] text-accent-blue" : "text-ink-300"}`}
        >
          <Ico name="SlidersHorizontal" className="h-4 w-4" />
          {search.activeFilterCount > 0 && (
            <Div className="absolute right-0 top-0 grid h-4 min-w-4 place-items-center rounded-full bg-accent-blue px-1 text-[9.5px] font-bold text-on-accent">
              {search.activeFilterCount}
            </Div>
          )}
        </Button>
      </Div>
      {chips.length > 0 && (
        <Div className="mt-2 flex flex-wrap gap-1">
          {chips.map((chip) => (
            <Button
              key={chip.key}
              label={`Remove filter ${chip.label}`}
              onClick={chip.remove}
              className="inline-flex max-w-full items-center gap-1 rounded-full bg-accent-blue/[0.12] px-2 py-1 text-[10.5px] font-medium text-accent-blue"
            >
              <Span className="shrink truncate">{chip.label}</Span>
              <Ico name="X" className="h-2.5 w-2.5" />
            </Button>
          ))}
          {chips.length > 1 && (
            <Button
              onClick={search.resetFilters}
              className="rounded-full px-2 py-1 text-[10.5px] text-ink-400"
            >
              Clear all
            </Button>
          )}
        </Div>
      )}
      {anchor && (
        <FilterPanel
          anchor={anchor}
          search={search}
          onClose={() => setAnchor(undefined)}
        />
      )}
    </View>
  );
}
