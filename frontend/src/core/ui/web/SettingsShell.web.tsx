import "./settings.css";
import type { ComponentChildren, ComponentType } from "preact";
import { useLayoutEffect, useRef, useState } from "preact/hooks";
import { useSettingsSearch } from "@/core/hooks/web/useSettingsSearch.web.ts";
import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  Search,
} from "@/core/ui/web/icons.web.tsx";
import { Select } from "@/core/ui/web/Select.web.tsx";

export interface SettingsShellItem<Id extends string> {
  id: Id;
  label: string;
  description: string;
  /** Titles and controls on the page, so search finds them. Keep in step with it. */
  features: string[];
  Icon: ComponentType<{ class?: string }>;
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
  actions?: ComponentChildren;
  children: ComponentChildren;
}) {
  const items = groups.flatMap((group) => group.items);
  const active = items.find((item) => item.id === activeId) ?? items[0];
  const ActiveIcon = active.Icon;
  const panel = useRef<HTMLElement>(null);

  useLayoutEffect(() => {
    panel.current?.scrollTo(0, 0);
  }, [activeId]);

  return (
    <div class="settings-page flex flex-1 flex-col min-h-0 min-w-0 overflow-hidden">
      <header class="codex-header top-chrome mobile-fixed-header z-20 flex-none border-b border-line px-3 pb-2 flex items-center gap-2 min-h-[52px]">
        <button
          type="button"
          onClick={onBack}
          class="inline-flex flex-none items-center gap-1.5 h-10 px-2 text-ink-200 hover:text-ink-50
                 hover:bg-tint-strong rounded-md text-sm"
        >
          <ChevronLeft class="w-4 h-4" /> Back to chat
        </button>
        <div class="min-w-0 flex-1 truncate text-sm font-semibold text-ink-50">
          {title}
        </div>
      </header>

      <div class="settings-layout flex flex-1 min-h-0 overflow-hidden">
        <SettingsNavigation
          groups={groups}
          activeId={activeId}
          onSelect={onSelect}
          onBack={onBack}
        />

        <main
          ref={panel}
          aria-labelledby="settings-section-title"
          class="flex-1 min-w-0 min-h-0 overflow-y-auto touch-scroll"
        >
          <div class="settings-content" data-section={activeId}>
            <header class="settings-section-heading">
              <span class="settings-section-icon" aria-hidden="true">
                <ActiveIcon class="h-5 w-5" />
              </span>
              <div class="min-w-0 flex-1">
                <h1 id="settings-section-title">{active.label}</h1>
                <p>{active.description}</p>
              </div>
              {actions}
            </header>

            {children}
          </div>
        </main>
      </div>
    </div>
  );
}

function SettingsNavigation<Id extends string>({
  groups,
  activeId,
  onSelect,
  onBack,
}: {
  groups: SettingsShellGroup<Id>[];
  activeId: Id;
  onSelect: (id: Id) => void;
  onBack: () => void;
}) {
  const [query, setQuery] = useState("");
  const settingsSearch = useSettingsSearch();
  const searching = query.trim() !== "";
  const sections = groups
    .map(({ label, items }) => ({
      label,
      items: items.flatMap((item) => {
        if (!searching) return [{ ...item, feature: undefined }];
        const found = settingsSearch.match(item, query);
        return found ? [{ ...item, feature: found.feature }] : [];
      }),
    }))
    .filter((section) => section.items.length > 0);

  return (
    <aside class="settings-sidebar">
      <div class="settings-sidebar-header">
        <div class="flex min-h-9 items-center gap-2.5 ps-2.5">
          <img
            src="/brand-mark.png"
            alt=""
            aria-hidden="true"
            class="h-6 w-6 flex-none"
          />
          <span class="truncate text-base font-semibold text-ink-50">
            Remote
          </span>
        </div>
        <button
          type="button"
          onClick={onBack}
          class="sidebar-nav-item pressable mt-3"
        >
          <ArrowLeft
            class="sidebar-nav-icon rtl:rotate-180"
            aria-hidden="true"
          />
          Back to chat
        </button>
      </div>
      <nav class="settings-nav scrollbar-thin" aria-label="Settings sections">
        <label class="settings-search">
          <Search class="h-4 w-4 flex-none" aria-hidden="true" />
          <input
            type="search"
            value={query}
            onInput={(event) => setQuery(event.currentTarget.value)}
            placeholder="Search settings"
            aria-label="Search settings sections"
          />
        </label>
        <div class="settings-nav-groups">
          {sections.map(({ label, items }) => (
            <div key={label} class="settings-nav-group">
              <h2 class="truncate">{label}</h2>
              {items.map(({ id, label, Icon, feature }) => (
                <button
                  key={id}
                  type="button"
                  aria-current={id === activeId ? "page" : undefined}
                  onClick={() => onSelect(id)}
                  class="settings-nav-item"
                >
                  <Icon class="h-4 w-4 flex-none" />
                  <span class="flex-1 min-w-0">
                    <span class="block">{label}</span>
                    {feature && (
                      <span class="block truncate text-xs font-normal text-ink-400">
                        {feature}
                      </span>
                    )}
                  </span>
                  {id === activeId && <ChevronRight class="h-3.5 w-3.5" />}
                </button>
              ))}
            </div>
          ))}
          {sections.length === 0 && (
            <p class="settings-search-empty">No sections match “{query}”</p>
          )}
        </div>
        <div class="settings-picker">
          <Select
            value={activeId}
            ariaLabel="Settings section"
            groups={groups.map(({ label, items }) => ({
              label,
              options: items.map(({ id, label }) => ({ value: id, label })),
            }))}
            onChange={(value) => {
              const selected = groups
                .flatMap((group) => group.items)
                .find((item) => item.id === value);
              if (selected) onSelect(selected.id);
            }}
          />
        </div>
      </nav>
    </aside>
  );
}
