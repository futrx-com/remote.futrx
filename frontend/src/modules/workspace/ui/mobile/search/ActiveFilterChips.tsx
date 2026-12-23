import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { FilterControl } from "@/modules/workspace/hooks/useWorkspaceSearch";

/** The active filters under the input, each removable in one tap. */
export function ActiveFilterChips({ search }: { search: FilterControl }) {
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

  if (!chips.length) return null;
  return (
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
  );
}
