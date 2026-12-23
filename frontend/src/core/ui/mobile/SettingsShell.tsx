import { useState, type ReactNode } from "react";
import { Image, ScrollView, View, useWindowDimensions } from "react-native";
import { useSettingsSearch } from "@/core/hooks/useSettingsSearch";
import type { Glyph } from "@/core/ui/mobile/Controls";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export interface SettingsShellItem<Id extends string> {
  id: Id;
  label: string;
  description: string;
  /** Titles and controls on the page, so search finds them. Keep in step with it. */
  features: string[];
  icon: Glyph;
}

export interface SettingsShellGroup<Id extends string> {
  label: string;
  items: SettingsShellItem<Id>[];
}

/** The frame every settings area shares: its own sidebar and a titled page. */
export function SettingsShell<Id extends string>({
  title,
  groups,
  activeId,
  onSelect,
  onBack,
  actions,
  children,
}: {
  /** Names the area in the top bar of narrow screens. */
  title: string;
  groups: SettingsShellGroup<Id>[];
  activeId: Id;
  onSelect: (id: Id) => void;
  onBack: () => void;
  /** Controls beside the page heading. */
  actions?: ReactNode;
  children: ReactNode;
}) {
  const { width } = useWindowDimensions();
  const wide = width >= 704;
  const [query, setQuery] = useState("");
  const [picker, setPicker] = useState(false);
  const search = useSettingsSearch();
  const items = groups.flatMap((group) => group.items);
  const active = items.find((item) => item.id === activeId) ?? items[0];
  const sections = groups
    .map(({ label, items }) => ({
      label,
      items: items.flatMap((item) => {
        if (!query.trim()) return [{ ...item, feature: undefined }];
        const match = search.match(item, query);
        return match ? [{ ...item, feature: match.feature }] : [];
      }),
    }))
    .filter(({ items }) => items.length);
  const back = (
    <Button
      onClick={onBack}
      className="flex min-h-10 items-center gap-1.5 rounded-md px-2 text-sm text-ink-200"
    >
      <Ico name={wide ? "ArrowLeft" : "ChevronLeft"} className="h-4 w-4" />
      <Span>Back to chat</Span>
    </Button>
  );
  return (
    <Div className="flex-1 bg-canvas">
      {!wide && (
        <Div className="flex min-h-[64px] items-center gap-3 border-b border-line px-5 py-3">
          {back}
          <Span className="min-w-0 flex-1 truncate text-sm font-semibold text-ink-50">
            {title}
          </Span>
          {actions}
        </Div>
      )}
      <Div className={wide ? "flex flex-1 bg-sidebar" : "flex-1"}>
        <Div
          className={
            wide
              ? "w-[292px] bg-sidebar px-3 pt-3"
              : "z-20 border-b border-line bg-sidebar px-4 py-2.5"
          }
        >
          {wide ? (
            <Div className="mb-3 gap-3">
              <Div className="flex min-h-9 items-center gap-2.5 pl-2.5">
                <Image
                  source={require("../../../../public/brand-mark.png")}
                  style={{ width: 24, height: 24 }}
                />
                <Span className="text-base font-semibold text-ink-50">
                  Remote
                </Span>
              </Div>
              {back}
            </Div>
          ) : (
            <Button
              onClick={() => setPicker(!picker)}
              label="Settings section"
              accessibilityState={{ expanded: picker }}
              className="flex min-h-11 items-center gap-2 rounded-control border border-line-strong bg-canvas px-3 text-base text-ink-100"
            >
              <Ico name={active.icon} className="h-4 w-4" />
              <Span className="flex-1">{active.label}</Span>
              <Ico name="ChevronDown" className="h-4 w-4" />
            </Button>
          )}
          {(wide || picker) && (
            <Div
              className={
                wide
                  ? "flex-1"
                  : "absolute left-4 right-4 top-full max-h-[360px] rounded-card border border-line bg-raised p-2 shadow-pop"
              }
            >
              <Div className="mb-3 flex min-h-11 items-center gap-2.5 rounded-xl border border-line-strong bg-canvas px-3">
                <Ico name="Search" className="h-4 w-4 text-ink-400" />
                <Input
                  value={query}
                  onChangeText={setQuery}
                  placeholder="Search settings"
                  accessibilityLabel="Search settings sections"
                  className="min-w-0 flex-1 text-[13px] text-ink-50"
                />
              </Div>
              <ScrollView keyboardShouldPersistTaps="handled">
                {sections.map(({ label, items }) => (
                  <Div key={label} className="mb-4">
                    <Span className="px-2.5 pb-2.5 text-[11px] font-semibold uppercase tracking-[0.075em] text-ink-400">
                      {label}
                    </Span>
                    {items.map((item) => (
                      <Button
                        key={item.id}
                        onClick={() => {
                          onSelect(item.id);
                          setPicker(false);
                          setQuery("");
                        }}
                        accessibilityState={{ selected: item.id === active.id }}
                        className={`flex min-h-[42px] items-center gap-2.5 rounded-[10px] border px-2.5 py-2 text-sm ${item.id === active.id ? "border-line-strong bg-tint-strong font-semibold text-ink-50" : "border-transparent text-ink-300"}`}
                      >
                        <Ico name={item.icon} className="h-4 w-4" />
                        <Div className="min-w-0 flex-1">
                          <Span>{item.label}</Span>
                          {!!item.feature && (
                            <Span className="truncate text-xs font-normal text-ink-400">
                              {item.feature}
                            </Span>
                          )}
                        </Div>
                        {item.id === active.id && (
                          <Ico name="ChevronRight" className="h-3.5 w-3.5" />
                        )}
                      </Button>
                    ))}
                  </Div>
                ))}
                {!sections.length && (
                  <Span className="px-2 py-2 text-xs text-ink-400">{`No sections match “${query}”`}</Span>
                )}
              </ScrollView>
            </Div>
          )}
        </Div>
        <ScrollView
          key={active.id}
          className={`min-w-0 flex-1 bg-canvas ${wide ? "rounded-l-panel border-l border-line" : ""}`}
          keyboardShouldPersistTaps="handled"
        >
          <Div className="w-full max-w-[1440px] self-center px-6 pb-12 pt-6">
            <Div className="mb-7 flex items-start gap-4 border-b border-line-strong pb-7 pt-2">
              <Div className="grid h-12 w-12 place-items-center rounded-panel border border-line-strong bg-tint">
                <Ico name={active.icon} className="h-5 w-5 text-ink-50" />
              </Div>
              <View className="min-w-0 flex-1 flex-col gap-2">
                <Span
                  accessibilityRole="header"
                  className="text-[28px] font-semibold tracking-[-0.98px] text-ink-50"
                >
                  {active.label}
                </Span>
                <Span className="text-[15px] text-ink-300">
                  {active.description}
                </Span>
              </View>
              {wide && actions}
            </Div>
            {children}
          </Div>
        </ScrollView>
      </Div>
    </Div>
  );
}
