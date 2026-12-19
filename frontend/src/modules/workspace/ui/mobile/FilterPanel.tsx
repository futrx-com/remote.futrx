import { useEffect, useState, type ReactNode } from "react";
import {
  Modal,
  Pressable,
  ScrollView,
  View,
  useWindowDimensions,
} from "react-native";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { useTheme } from "@/core/ui/mobile/Controls";
import {
  DATE_FIELD_OPTIONS,
  DATE_PRESET_OPTIONS,
  FACET_INLINE_FILTER_THRESHOLD,
  SORT_OPTIONS,
} from "@/modules/workspace/constants/search";
import type {
  WorkspaceSearch,
  FilterControl,
} from "@/modules/workspace/hooks/useWorkspaceSearch";
import type { FacetView } from "@/modules/workspace/models/search";
import { palette } from "@/styles/theme";
import { themeVars } from "@/styles/themeVars";

function Section({
  title,
  children,
  count = 0,
  initiallyOpen = false,
  clear,
}: {
  title: string;
  children: ReactNode;
  count?: number;
  initiallyOpen?: boolean;
  clear?: () => void;
}) {
  const [open, setOpen] = useState(initiallyOpen);
  return (
    <Div className="border-b border-line">
      <Div className="flex items-center px-2">
        <Button
          className="flex flex-1 items-center gap-2 py-2.5 text-xs font-semibold text-ink-100"
          onClick={() => setOpen(!open)}
          accessibilityState={{ expanded: open }}
        >
          <Ico
            name={open ? "ChevronDown" : "ChevronRight"}
            className="h-3 w-3 text-ink-400"
          />
          <Span>{title}</Span>
          {!!count && <Span className="text-accent-blue">{count}</Span>}
        </Button>
        {!!count && clear && (
          <Button
            onClick={clear}
            label={`Clear ${title}`}
            className="px-2 py-2 text-xs text-ink-300"
          >
            Clear
          </Button>
        )}
      </Div>
      {open && <Div className="gap-1 px-2 pb-2">{children}</Div>}
    </Div>
  );
}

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

function Facet({ facet, search }: { facet: FacetView; search: FilterControl }) {
  const [query, setQuery] = useState("");
  const term = query.trim().toLowerCase();
  const options = facet.options.filter(({ label, hint }) =>
    `${label} ${hint ?? ""}`.toLowerCase().includes(term),
  );
  return (
    <Section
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
    </Section>
  );
}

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
                <Facet key={facet.id} facet={facet} search={search} />
              ))}
            <Section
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
                  onSelect={() =>
                    search.setDateFilter({ ...date, field: value })
                  }
                />
              ))}
              {DATE_PRESET_OPTIONS.map(({ value, label }) => (
                <Choice
                  key={value}
                  label={label}
                  selected={date.preset === value}
                  onSelect={() =>
                    search.setDateFilter({ ...date, preset: value })
                  }
                />
              ))}
              {date.preset === "custom" &&
                (["from", "to"] as const).map((key) => (
                  <Input
                    key={key}
                    value={date[key] ?? ""}
                    placeholder={
                      key === "from" ? "From YYYY-MM-DD" : "To YYYY-MM-DD"
                    }
                    accessibilityLabel={
                      key === "from" ? "Start date" : "End date"
                    }
                    maxLength={10}
                    onChangeText={(text) =>
                      search.setDateFilter({ ...date, [key]: text })
                    }
                    className="min-h-9 rounded-control border border-line bg-canvas text-xs text-ink-100"
                    style={{ paddingHorizontal: 8 }}
                  />
                ))}
            </Section>
            <Section
              title="Advanced"
              count={advanced.reduce(
                (sum, facet) => sum + facet.selected.length,
                0,
              )}
            >
              {advanced.map((facet) => (
                <Facet key={facet.id} facet={facet} search={search} />
              ))}
            </Section>
            <Section
              title={`Sort · ${SORT_OPTIONS.find(({ value }) => value === search.sort)?.label}`}
            >
              {SORT_OPTIONS.map(({ value, label }) => (
                <Choice
                  key={value}
                  label={label}
                  selected={search.sort === value}
                  onSelect={() => search.setSort(value)}
                />
              ))}
            </Section>
          </ScrollView>
          <Div className="border-t border-line px-3 py-2">
            <Span className="text-xs text-ink-300">
              {search.loading
                ? "Searching…"
                : `${search.outcome.hits.length} ${search.outcome.hits.length === 1 ? "chat" : "chats"}`}
            </Span>
          </Div>
        </Div>
      </View>
    </Modal>
  );
}
