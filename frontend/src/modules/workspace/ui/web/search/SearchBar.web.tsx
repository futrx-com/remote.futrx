import { useRef, useState } from "react";
import type {
  FilterControl,
  QueryControl,
} from "@/modules/workspace/hooks/useWorkspaceSearch.ts";
import { useDismissKeyDown } from "@/core/hooks/useDismissKeyDown.ts";
import { useDismissOnOutside } from "@/core/hooks/web/useDismissOnOutside.web.ts";
import { ExtensionSlot } from "@/modules/applications/ui/web/ExtensionSlot.web.tsx";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import { ActiveFilterChips } from "@/modules/workspace/ui/web/search/ActiveFilterChips.web.tsx";
import { FilterPanel } from "@/modules/workspace/ui/web/search/FilterPanel.web.tsx";
import { Search, SlidersHorizontal, X } from "@/core/ui/web/icons.web.tsx";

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

  useDismissOnOutside(filtersOpen, () => setFiltersOpen(false), rootRef);

  const onKeyDown = useDismissKeyDown((event) => {
    event.stopPropagation();
    if (search.query) search.setQuery("");
    else {
      onDismiss();
      inputRef.current?.blur();
    }
  });

  const showClear = search.query.length > 0;

  return (
    <div ref={rootRef} className="relative">
      <div className="sidebar-search flex h-10 items-center rounded-xl border border-line-strong bg-canvas ps-2.5 pe-1 transition-colors max-md:h-12 focus-within:border-accent-blue/60 focus-within:ring-2 focus-within:ring-accent-blue/15">
        <label className="flex h-full min-w-0 flex-1 items-center gap-2.5">
          <Search
            className="size-[17px] flex-none text-ink-300"
            aria-hidden="true"
          />
          <input
            ref={inputRef}
            value={search.query}
            onInput={(event) =>
              search.setQuery((event.currentTarget as HTMLInputElement).value)
            }
            onKeyDown={onKeyDown}
            placeholder="Search"
            className="min-w-0 flex-1 bg-transparent text-sm max-md:text-base text-ink-100 placeholder:text-ink-400 focus:outline-none"
            autoComplete="off"
            spellCheck={false}
            // An Arabic or Hebrew query reads right-to-left; let the browser
            // pick the direction from what was typed rather than forcing LTR.
            dir="auto"
            aria-label="Search chats and projects"
          />
        </label>
        {showClear && (
          <button
            type="button"
            onClick={() => {
              search.setQuery("");
              inputRef.current?.focus();
            }}
            className="grid size-7 max-md:size-11 flex-none place-items-center rounded text-ink-400 hover:bg-tint-strong hover:text-ink-100 transition-colors"
            aria-label="Clear search"
          >
            <X className="size-3.5" aria-hidden="true" />
          </button>
        )}
        <ExtensionSlot name={EXTENSION_SLOTS.sidebarSearchActions} />
        <span
          aria-hidden="true"
          className="mx-1 h-4 w-px flex-none bg-line-strong"
        />
        <button
          type="button"
          onClick={() => setFiltersOpen((open) => !open)}
          className={`relative grid h-8 w-8 flex-none place-items-center rounded-lg max-md:h-11 max-md:w-11 transition-colors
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
          <SlidersHorizontal className="size-4" aria-hidden="true" />
          {search.activeFilterCount > 0 && (
            <span className="absolute -right-0.5 -top-0.5 grid h-4 min-w-4 place-items-center rounded-full bg-accent-blue px-1 text-[9.5px] font-bold leading-none text-on-accent">
              {search.activeFilterCount}
            </span>
          )}
        </button>
      </div>

      <ActiveFilterChips search={search} />

      {filtersOpen && (
        <div className="absolute left-0 right-0 top-full z-50 mt-1.5">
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
