import { useEffect } from "react";
import {
  Modal,
  Pressable,
  ScrollView,
  View,
  useWindowDimensions,
} from "react-native";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { Select } from "@/core/ui/mobile/Select";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { SORT_OPTIONS } from "@/modules/workspace/constants/search";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch";
import type { SortId } from "@/modules/workspace/models/search";
import { DateRangeControl } from "@/modules/workspace/ui/mobile/search/DateRangeControl";
import { FilterSection } from "@/modules/workspace/ui/mobile/search/FilterSection";
import { MultiSelectList } from "@/modules/workspace/ui/mobile/search/MultiSelectList";
import { palette } from "@/styles/theme";
import { themeVars } from "@/styles/themeVars";

export function FilterPanel({
  search,
  anchor,
  onClose,
}: {
  search: WorkspaceSearch;
  anchor: { left: number; top: number; width: number };
  onClose: () => void;
}) {
  const theme = useTheme();
  const { height } = useWindowDimensions();
  const { retainCounts } = search;
  useEffect(() => retainCounts(), [retainCounts]);
  const date = search.filters.date;
  const advanced = search.facetViews.filter((facet) => facet.advanced);
  return (
    <Modal
      transparent
      statusBarTranslucent
      animationType="fade"
      onRequestClose={onClose}
    >
      <View
        style={[
          { flex: 1 },
          themeVars[theme === palette.dark ? "dark" : "light"],
        ]}
      >
        <Pressable
          className="absolute inset-0"
          onPress={onClose}
          accessibilityLabel="Dismiss filters"
        />
        <Div
          accessibilityViewIsModal
          className="absolute overflow-hidden rounded-card border border-line bg-raised shadow-pop"
          style={{
            ...anchor,
            height: Math.min(
              512,
              height * 0.7,
              Math.max(100, height - anchor.top - 12),
            ),
          }}
        >
          <Div className="flex items-center gap-2 border-b border-line px-3 py-2">
            <Span className="text-xs font-semibold text-ink-50">Filters</Span>
            {search.hasActiveFilters && (
              <Button
                onClick={search.resetFilters}
                className="px-2 py-2 text-xs text-ink-300"
              >
                Reset all
              </Button>
            )}
            <Button
              onClick={onClose}
              label="Close filters"
              className="ml-auto grid h-8 w-8 place-items-center text-ink-300"
            >
              <Ico name="X" className="h-3.5 w-3.5" />
            </Button>
          </Div>
          <ScrollView
            className="flex-1 px-1"
            keyboardShouldPersistTaps="handled"
          >
            {search.facetViews
              .filter((facet) => !facet.advanced)
              .map((facet) => (
                <MultiSelectList key={facet.id} facet={facet} search={search} />
              ))}
            <DateRangeControl search={search} />
            <FilterSection
              title="Advanced"
              count={advanced.reduce(
                (sum, facet) => sum + facet.selected.length,
                0,
              )}
            >
              {advanced.map((facet) => (
                <MultiSelectList key={facet.id} facet={facet} search={search} />
              ))}
            </FilterSection>
          </ScrollView>
          <Div className="flex flex-row items-center gap-2 border-t border-line px-3 py-2">
            <Span className="flex-1 text-xs text-ink-300">
              {search.loading
                ? "Searching…"
                : `${search.outcome.hits.length} ${search.outcome.hits.length === 1 ? "chat" : "chats"}`}
            </Span>
            <Span className="text-xs text-ink-300">Sort</Span>
            <Select
              value={search.sort}
              onChange={(value) => search.setSort(value as SortId)}
              ariaLabel="Sort chats"
              wrapperClass="w-auto shrink-0"
              className="w-auto rounded-control px-1.5 text-[11px]"
              options={SORT_OPTIONS.map((option) => ({
                value: option.value,
                label: option.label,
              }))}
            />
          </Div>
        </Div>
      </View>
    </Modal>
  );
}
