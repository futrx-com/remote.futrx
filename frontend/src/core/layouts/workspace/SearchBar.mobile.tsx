import { useRef, useState } from "react";
import { View, type TextInput } from "react-native";
import { Button, Div, Input } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions";
import { ExtensionSlot } from "@/modules/applications/ui/mobile/ExtensionSlot";
import { ActiveFilterChips } from "@/modules/workspace/ui/mobile/search/ActiveFilterChips";
import { FilterPanel } from "@/modules/workspace/ui/mobile/search/FilterPanel";

export function SearchBar({ search }: { search: WorkspaceSearch }) {
  const [anchor, setAnchor] = useState<{
    left: number;
    top: number;
    width: number;
  }>();
  const anchorRef = useRef<View>(null);
  const filtersOpen = !!anchor;
  const inputRef = useRef<TextInput>(null);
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
        <ExtensionSlot name={EXTENSION_SLOTS.sidebarSearchActions} />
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
      <ActiveFilterChips search={search} />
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
