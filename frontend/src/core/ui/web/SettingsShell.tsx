import "./settings.css";
import { type ReactNode, type ComponentType } from "react";
import { useLayoutEffect, useRef, useState } from "react";
import { useSettingsSearch } from "@/core/hooks/useSettingsSearch.ts";
import {
  ArrowLeft,
  ChevronLeft,
  ChevronRight,
  Search,
} from "@/core/ui/web/icons.tsx";
import { Select } from "@/core/ui/web/Select.tsx";

export interface SettingsShellItem<Id extends string> {
  id: Id;
  label: string;
  description: string;
  /** Titles and controls on the page, so search finds them. Keep in step with it. */
  features: string[];
  Icon: ComponentType<{ className?: string }>;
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
  const items = groups.flatMap((group) => group.items);
  const active = items.find((item) => item.id === activeId) ?? items[0];
  const ActiveIcon = active.Icon;
  const panel = useRef<HTMLElement>(null);

  useLayoutEffect(() => {
    panel.current?.scrollTo(0, 0);
  }, [activeId]);

  return (
    <div className="settings-page flex flex-1 flex-col min-h-0 min-w-0 overflow-hidden">
      <header
        data-tauri-drag-region="deep"
        className="codex-header top-chrome mobile-fixed-header z-20 flex-none border-b border-line px-3 pb-2 flex items-center gap-2 min-h-[52px]"
      >
        <button
          type="button"
          onClick={onBack}
          className="inline-flex flex-none items-center gap-1.5 h-10 px-2 text-ink-200 hover:text-ink-50
                 hover:bg-tint-strong rounded-md text-sm"
        >
          <ChevronLeft className="w-4 h-4" /> Back to chat
        </button>
        <div className="min-w-0 flex-1 truncate text-sm font-semibold text-ink-50">
          {title}
        </div>
      </header>

      <div className="settings-layout flex flex-1 min-h-0 overflow-hidden">
        <SettingsNavigation
          groups={groups}
          activeId={activeId}
          onSelect={onSelect}
          onBack={onBack}
        />

        <main
          ref={panel}
          aria-labelledby="settings-section-title"
          className="flex-1 min-w-0 min-h-0 overflow-y-auto touch-scroll"
        >
          <div className="settings-content" data-section={activeId}>
            <header className="settings-section-heading">
              <span className="settings-section-icon" aria-hidden="true">
                <ActiveIcon className="h-5 w-5" />
              </span>
              <div className="min-w-0 flex-1">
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
    <aside className="settings-sidebar" data-tauri-drag-region="deep">
      <div className="settings-sidebar-header">
        <div className="flex min-h-9 items-center gap-2.5 ps-2.5">
          <img
            src="/brand-mark.png"
            alt=""
            aria-hidden="true"
            className="h-6 w-6 flex-none"
          />
          <span className="truncate text-base font-semibold text-ink-50">
            Remote
          </span>
        </div>
        <button
          type="button"
          onClick={onBack}
          className="sidebar-nav-item pressable mt-3"
        >
          <ArrowLeft
            className="sidebar-nav-icon rtl:rotate-180"
            aria-hidden="true"
          />
          Back to chat
        </button>
      </div>
      <nav
        className="settings-nav scrollbar-thin"
        aria-label="Settings sections"
      >
        <label className="settings-search">
          <Search className="h-4 w-4 flex-none" aria-hidden="true" />
          <input
            type="search"
            value={query}
            onInput={(event) => setQuery(event.currentTarget.value)}
            placeholder="Search settings"
            aria-label="Search settings sections"
          />
        </label>
        <div className="settings-nav-groups">
          {sections.map(({ label, items }) => (
            <div key={label} className="settings-nav-group">
              <h2 className="truncate">{label}</h2>
              {items.map(({ id, label, Icon, feature }) => (
                <button
                  key={id}
                  type="button"
                  aria-current={id === activeId ? "page" : undefined}
                  onClick={() => onSelect(id)}
                  className="settings-nav-item"
                >
                  <Icon className="h-4 w-4 flex-none" />
                  <span className="flex-1 min-w-0">
                    <span className="block">{label}</span>
                    {feature && (
                      <span className="block truncate text-xs font-normal text-ink-400">
                        {feature}
                      </span>
                    )}
                  </span>
                  {id === activeId && <ChevronRight className="h-3.5 w-3.5" />}
                </button>
              ))}
            </div>
          ))}
          {sections.length === 0 && (
            <p className="settings-search-empty">No sections match “{query}”</p>
          )}
        </div>
        <div className="settings-picker">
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
