import { MAX_PALETTE_RESULTS } from "@/modules/workspace/constants/search.ts";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch.ts";
import { ActiveFilterChips } from "@/modules/workspace/ui/web/search/ActiveFilterChips.web.tsx";
import { useSearchPaletteController } from "@/modules/workspace/hooks/useSearchPaletteController.web.ts";
import { FilterPanelBody } from "@/modules/workspace/ui/web/search/FilterPanel.web.tsx";
import { PaletteResultRow } from "@/modules/workspace/ui/web/search/PaletteResultRow.web.tsx";
import { Search, SlidersHorizontal } from "@/core/ui/web/icons.web.tsx";

/**
 * Centered spotlight search, opened with Cmd/Ctrl+P or Cmd/Ctrl+K.
 *
 * It carries its own filter selection, separate from the sidebar's: a scratch
 * surface you open, use and dismiss should not re-scope the list behind it, or
 * outlive the session. What is selected here is surfaced as chips rather than
 * left implicit.
 */
export function CommandPalette({
  search,
  open,
  onClose,
  onSelectChat,
}: {
  search: WorkspaceSearch;
  open: boolean;
  onClose: () => void;
  onSelectChat: (chatId: string) => void;
}) {
  const {
    activeIndex,
    filtersOpen,
    inputRef,
    listRef,
    results,
    closeFilters,
    choose,
    onKeyDown,
    activateResult,
    toggleFilters,
  } = useSearchPaletteController({ search, open, onClose, onSelectChat });

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-[60] flex items-start justify-center overflow-hidden bg-black/55
             safe-dialog search-dialog backdrop-blur-[3px] modal-backdrop-fade"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Search chats"
        className="theme-menu-surface modal-card-pop flex max-h-full w-full max-w-[640px] flex-col
               overflow-hidden rounded-panel border border-line bg-raised shadow-modal"
        onKeyDown={onKeyDown}
      >
        <div className="flex flex-none items-center gap-2.5 border-b border-line px-4 py-3">
          <Search className="h-4 w-4 flex-none text-ink-300" />
          <input
            ref={inputRef}
            value={search.query}
            onInput={(event) =>
              search.setQuery((event.currentTarget as HTMLInputElement).value)
            }
            placeholder="Search chats and projects"
            className="min-w-0 flex-1 bg-transparent text-[15px] text-ink-50 placeholder:text-ink-400 focus:outline-none"
            autoComplete="off"
            spellCheck={false}
            // An Arabic or Hebrew query reads right-to-left; let the browser
            // pick the direction from what was typed rather than forcing LTR.
            dir="auto"
            aria-label="Search chats and projects"
          />
          <button
            type="button"
            onClick={toggleFilters}
            className={`flex flex-none items-center gap-1 rounded-full px-2 py-1 text-[10.5px] font-semibold transition-colors
                    ${
                      filtersOpen || search.hasActiveFilters
                        ? "bg-accent-blue/[0.14] text-accent-blue"
                        : "text-ink-300 hover:bg-tint-strong hover:text-ink-50"
                    }`}
            aria-label="Filters"
            aria-haspopup="dialog"
            aria-expanded={filtersOpen}
            title="Filters"
          >
            <SlidersHorizontal className="h-3.5 w-3.5" />
            {search.activeFilterCount > 0 && search.activeFilterCount}
          </button>
        </div>

        {/* The chips restate what the menu already shows, so they step aside for it. */}
        {!filtersOpen && search.activeFilterCount > 0 && (
          <div className="flex-none border-b border-line px-4 pb-2.5">
            <ActiveFilterChips search={search} />
          </div>
        )}

        {filtersOpen ? (
          <div className="flex min-h-0 flex-1 flex-col">
            <FilterPanelBody
              search={search}
              resultCount={search.outcome.hits.length}
              onClose={closeFilters}
            />
          </div>
        ) : (
          <div
            ref={listRef}
            className="min-h-0 flex-1 overflow-y-auto touch-scroll scrollbar-thin p-1.5"
          >
            {results.length === 0 ? (
              <p
                role={search.error ? "alert" : "status"}
                className="px-3 py-8 text-center text-[13px] text-ink-400"
              >
                {search.error ||
                  (search.loading
                    ? "Searching chats…"
                    : search.isSearching
                      ? "No chats match."
                      : "Start typing to search.")}
              </p>
            ) : (
              results.map((hit, index) => (
                <PaletteResultRow
                  key={hit.doc.chat.id}
                  hit={hit}
                  active={index === activeIndex}
                  reason={search.describeMatch(hit)}
                  onActivate={() => activateResult(index)}
                  onSelect={() => choose(index)}
                />
              ))
            )}
          </div>
        )}

        {/* The filter menu carries its own count and sort footer. */}
        {!filtersOpen && (
          <footer className="flex flex-none items-center gap-3 border-t border-line px-4 py-2 text-[10.5px] text-ink-400">
            <span>
              <kbd className="rounded bg-tint-strong px-1 py-0.5 font-mono">
                ↑
              </kbd>{" "}
              <kbd className="rounded bg-tint-strong px-1 py-0.5 font-mono">
                ↓
              </kbd>{" "}
              navigate
            </span>
            <span>
              <kbd className="rounded bg-tint-strong px-1 py-0.5 font-mono">
                ↵
              </kbd>{" "}
              open
            </span>
            <span>
              <kbd className="rounded bg-tint-strong px-1 py-0.5 font-mono">
                esc
              </kbd>{" "}
              close
            </span>
            <span className="ml-auto tabular-nums">
              {search.outcome.hits.length} of {search.outcome.total}
              {search.outcome.hits.length > MAX_PALETTE_RESULTS &&
                ` · showing ${MAX_PALETTE_RESULTS}`}
            </span>
          </footer>
        )}
      </div>
    </div>
  );
}
