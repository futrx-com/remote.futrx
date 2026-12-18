import type { KeyboardEvent as ReactKeyboardEvent } from "react";
import { useRef } from "react";

export interface HarnessTab<T extends string> {
  id: T;
  label: string;
  count: number;
}

/** The tab ids a panel names in `id` and `aria-labelledby`. */
export function harnessTabIds(id: string) {
  return { tab: `harness-tab-${id}`, panel: `harness-panel-${id}` };
}

// A row of tabs for the Harnesses settings page. Arrow keys, Home and End move
// between tabs and select the one they reach; Tab moves on into the panel.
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
  const listRef = useRef<HTMLDivElement>(null);

  function move(event: ReactKeyboardEvent, index: number) {
    const last = tabs.length - 1;
    const next =
      event.key === "ArrowRight"
        ? index === last
          ? 0
          : index + 1
        : event.key === "ArrowLeft"
          ? index === 0
            ? last
            : index - 1
          : event.key === "Home"
            ? 0
            : event.key === "End"
              ? last
              : -1;
    if (next < 0) return;
    event.preventDefault();
    onSelect(tabs[next].id);
    listRef.current
      ?.querySelectorAll<HTMLButtonElement>("[role=tab]")
      [next]?.focus();
  }

  return (
    <div
      ref={listRef}
      role="tablist"
      aria-label={label}
      className="inline-flex max-w-full gap-1 overflow-x-auto rounded-lg bg-tint p-1"
    >
      {tabs.map((tab, index) => {
        const active = tab.id === selected;
        const ids = harnessTabIds(tab.id);
        return (
          <button
            key={tab.id}
            id={ids.tab}
            type="button"
            role="tab"
            aria-selected={active}
            aria-controls={ids.panel}
            tabIndex={active ? 0 : -1}
            onClick={() => onSelect(tab.id)}
            onKeyDown={(event) => move(event, index)}
            className={`inline-flex flex-none items-center gap-2 whitespace-nowrap rounded-md px-3 py-1.5 text-[13px] font-medium transition-colors ${
              active
                ? "bg-tint-strong text-ink-50"
                : "text-ink-300 hover:text-ink-100"
            }`}
          >
            {tab.label}
            <span
              className={`rounded-full px-1.5 text-[11px] leading-[18px] tabular-nums ${
                active ? "bg-tint-active text-ink-100" : "bg-tint text-ink-400"
              }`}
            >
              {tab.count}
            </span>
          </button>
        );
      })}
    </div>
  );
}
