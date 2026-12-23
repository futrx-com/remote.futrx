import { ScrollView } from "react-native";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

export interface HarnessTab<T extends string> {
  id: T;
  label: string;
  count: number;
}

/** The tab ids a panel names in `id` and `aria-labelledby`. */
export function harnessTabIds(id: string) {
  return { tab: `harness-tab-${id}`, panel: `harness-panel-${id}` };
}

// A row of tabs for the Harnesses settings page.
export function HarnessTabList<T extends string>({
  label,
  tabs,
  selected,
  onSelect,
}: {
  label: string;
  tabs: HarnessTab<T>[];
  selected: T;
  onSelect: (id: T) => void;
}) {
  return (
    <ScrollView
      horizontal
      showsHorizontalScrollIndicator={false}
      accessibilityRole="tablist"
      accessibilityLabel={label}
      className="max-w-full flex-grow-0 self-start rounded-lg bg-tint"
      contentContainerStyle={{ gap: 4, padding: 4 }}
    >
      {tabs.map((tab) => {
        const active = tab.id === selected;
        return (
          <Button
            key={tab.id}
            accessibilityRole="tab"
            accessibilityState={{ selected: active }}
            onClick={() => onSelect(tab.id)}
            className={`inline-flex flex-none items-center gap-2 rounded-md px-3 py-1.5 text-[13px] font-medium ${
              active ? "bg-tint-strong text-ink-50" : "text-ink-300"
            }`}
          >
            <Span>{tab.label}</Span>
            <Div
              className={`rounded-full px-1.5 ${active ? "bg-tint-active" : "bg-tint"}`}
            >
              <Span
                className={`text-[11px] leading-[18px] tabular-nums ${
                  active ? "text-ink-100" : "text-ink-400"
                }`}
              >
                {tab.count}
              </Span>
            </Div>
          </Button>
        );
      })}
    </ScrollView>
  );
}
