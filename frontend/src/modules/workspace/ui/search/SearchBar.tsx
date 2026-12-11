import { useEffect, useRef, useState } from "preact/hooks";
import type {
  FilterControl,
  QueryControl,
} from "@/modules/workspace/hooks/useWorkspaceSearch.ts";
import { useDismissKeyDown } from "@/core/hooks/useDismissKeyDown.ts";
import { useDismissOnOutside } from "@/core/hooks/useDismissOnOutside.ts";
import { ExtensionSlot } from "@/modules/applications/ui/ExtensionSlot.tsx";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import { ActiveFilterChips } from "@/modules/workspace/ui/search/ActiveFilterChips.tsx";
import { FilterPanel } from "@/modules/workspace/ui/search/FilterPanel.tsx";
import { Search, SlidersHorizontal, X } from "@/core/ui/icons.tsx";

/**
 * The sidebar search row: a plain keyword input plus the filter menu trigger.
 *
 * Keeping the input free of query syntax is deliberate — the filters live
 * behind a discoverable button so nobody has to learn a grammar to use them.
 */
export function SearchBar({
  search,
  resultCount,
  onDismiss,
}: {
  search: QueryControl & FilterControl;
  resultCount: number;
  /** Escape on an already empty field: the user is done searching. */
  onDismiss: () => void;
}) {
  const [filtersOpen, setFiltersOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  // The field only mounts when asked for, so it takes the cursor right away.
  useEffect(() => inputRef.current?.focus(), []);

  useDismissOnOutside(filtersOpen, () => setFiltersOpen(false), rootRef);

  const onKeyDown = useDismissKeyDown((event) => {
    // One Escape, one obvious effect: clear the query, then close the field,
    // and only then let it reach the sidebar.
    event.stopPropagation();
    if (search.query) search.setQuery("");
    else onDismiss();
  });

  const showClear = search.query.length > 0;

  return (
    <div ref={rootRef} class="relative">
      <div class="flex items-center gap-1.5">
        <label
          class="sidebar-search flex h-10 min-w-0 flex-1 items-center gap-3 rounded-xl border border-line px-2.5 transition-colors
                      hover:bg-tint focus-within:bg-inset max-md:h-11 focus-within:ring-1 focus-within:ring-accent-blue/50"
        >
          <Search class="h-[18px] w-[18px] flex-none text-ink-300" />
          <input
            ref={inputRef}
            value={search.query}
            onInput={(event) =>
              search.setQuery((event.currentTarget as HTMLInputElement).value)
            }
            onKeyDown={onKeyDown}
            placeholder="Search"
            class="min-w-0 flex-1 bg-transparent text-sm font-medium text-ink-100 placeholder:text-ink-400 focus:outline-none"
            autocomplete="off"
            spellcheck={false}
            // An Arabic or Hebrew query reads right-to-left; let the browser
            // pick the direction from what was typed rather than forcing LTR.
            dir="auto"
            aria-label="Search chats and projects"
          />
          <ExtensionSlot name={EXTENSION_SLOTS.sidebarSearchActions} />
          {showClear && (
            <button
              type="button"
              onClick={() => {
                search.setQuery("");
                inputRef.current?.focus();
              }}
              class="grid h-5 w-5 flex-none place-items-center rounded text-ink-400 hover:bg-tint-strong hover:text-ink-100 transition-colors"
              aria-label="Clear search"
            >
              <X class="h-3 w-3" />
            </button>
          )}
        </label>

        <button
          type="button"
          onClick={() => setFiltersOpen((open) => !open)}
          class={`relative grid h-8 w-8 flex-none place-items-center rounded-lg max-md:h-11 max-md:w-11 transition-colors
                  ${
                    filtersOpen || search.hasActiveFilters
                      ? "bg-accent-blue/[0.16] text-accent-blue"
                      : "text-ink-300 hover:bg-tint-strong hover:text-ink-50"
                  }`}
          aria-label="Filters"
          aria-haspopup="dialog"
          aria-expanded={filtersOpen}
          title="Filters"
        >
          <SlidersHorizontal class="h-3.5 w-3.5" />
          {search.activeFilterCount > 0 && (
            <span class="absolute -right-0.5 -top-0.5 grid h-4 min-w-4 place-items-center rounded-full bg-accent-blue px-1 text-[9.5px] font-bold leading-none text-on-accent">
              {search.activeFilterCount}
            </span>
          )}
        </button>
      </div>

      <ActiveFilterChips search={search} />

      {filtersOpen && (
        <div class="absolute left-0 right-0 top-full z-50 mt-1.5">
          <FilterPanel
            search={search}
            resultCount={resultCount}
            onClose={() => setFiltersOpen(false)}
          />
        </div>
      )}
    </div>
  );
}
