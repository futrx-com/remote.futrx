import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type {
  ChatProvider,
  SelectedSkill,
} from "@/modules/chat/models/chat.ts";
import { useSkillState } from "@/modules/chat/hooks/useSkillState.ts";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";
import { useFilteredSkills } from "@/modules/chat/hooks/useFilteredSkills.ts";
import { useAvailableSkills } from "@/modules/chat/hooks/useAvailableSkills.ts";
import { ChevronDown, Code, Search } from "@/core/ui/web/icons.web.tsx";

const MENU_MAX_WIDTH = 460;
const MENU_MAX_HEIGHT = 360;
const MENU_MIN_HEIGHT = 180;
const MENU_GAP = 8;

interface MenuStyle {
  left: number;
  bottom: number;
  width: number;
  maxHeight: number;
}

export function SkillPicker({
  provider,
  providerLabel,
  projectId,
  selectedCount,
  selectedSkills,
  loadedSkills,
  onSelect,
}: {
  provider: ChatProvider;
  providerLabel: string;
  projectId?: string;
  selectedCount: number;
  selectedSkills: SelectedSkill[];
  loadedSkills: SelectedSkill[];
  onSelect: (skill: RegisteredSkill) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [menuStyle, setMenuStyle] = useState<MenuStyle | null>(null);
  const { skills, loading, error } = useAvailableSkills(provider, projectId);
  const rootRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    setOpen(false);
    setQuery("");
  }, [provider, projectId]);

  useEffect(() => {
    if (!open) return;
    const id = window.setTimeout(() => searchRef.current?.focus(), 0);
    function closeOnOutsideClick(event: MouseEvent) {
      const target = event.target as Node | null;
      if (target && !rootRef.current?.contains(target)) setOpen(false);
    }
    window.addEventListener("mousedown", closeOnOutsideClick);
    return () => {
      window.clearTimeout(id);
      window.removeEventListener("mousedown", closeOnOutsideClick);
    };
  }, [open]);

  // The composer lives inside an `overflow-hidden` thread column, so an absolutely
  // positioned panel wider than the trigger gets clipped. Pin it to the viewport and
  // keep it inside the composer card instead.
  useLayoutEffect(() => {
    if (!open) {
      setMenuStyle(null);
      return;
    }
    function place() {
      const root = rootRef.current;
      if (!root) return;
      const trigger = root.getBoundingClientRect();
      const bounds = (
        root.closest(".codex-composer-card") ?? document.documentElement
      ).getBoundingClientRect();
      const width = Math.min(MENU_MAX_WIDTH, bounds.width);
      const left = Math.min(
        Math.max(trigger.right - width, bounds.left),
        Math.max(bounds.right - width, bounds.left),
      );
      setMenuStyle({
        left,
        width,
        bottom: window.innerHeight - trigger.top + MENU_GAP,
        maxHeight: Math.max(
          Math.min(MENU_MAX_HEIGHT, trigger.top - MENU_GAP * 2),
          MENU_MIN_HEIGHT,
        ),
      });
    }
    place();
    window.addEventListener("resize", place);
    return () => window.removeEventListener("resize", place);
  }, [open]);

  const filteredSkills = useFilteredSkills(skills, query);

  const stateOf = useSkillState(provider, selectedSkills, loadedSkills);

  function choose(skill: RegisteredSkill) {
    if (stateOf(skill)) return;
    onSelect(skill);
    setOpen(false);
    setQuery("");
  }

  return (
    <div ref={rootRef} className="codex-skill-control-root relative flex-none">
      <button
        type="button"
        onClick={() => setOpen((value) => !value)}
        className={`codex-skill-control flex h-8 w-full items-center justify-between gap-1.5 rounded-lg px-2 text-left transition
                ${open ? "bg-accent-blue/[0.14] text-accent-blue" : "text-ink-300 hover:bg-tint-strong hover:text-ink-100"}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        title={`${providerLabel} skills`}
      >
        <span className="flex min-w-0 items-center gap-1.5">
          <Code className="h-3 w-3 flex-none" />
          <span className="truncate text-[12.5px] font-medium">Skills</span>
        </span>
        <span className="inline-flex flex-none items-center gap-1">
          <span className="rounded bg-tint-strong px-1 py-0.5 text-[10px] leading-none text-ink-300">
            {selectedCount > 0
              ? selectedCount
              : loading
                ? "..."
                : skills.length}
          </span>
          <ChevronDown className="h-3 w-3 flex-none" />
        </span>
      </button>

      {open && (
        <div
          className="theme-menu-surface fixed z-40 flex flex-col rounded-xl border border-line bg-raised shadow-pop overflow-hidden"
          style={{
            left: `${menuStyle?.left ?? 0}px`,
            bottom: `${menuStyle?.bottom ?? 0}px`,
            width: `${menuStyle?.width ?? MENU_MAX_WIDTH}px`,
            maxHeight: `${menuStyle?.maxHeight ?? MENU_MAX_HEIGHT}px`,
            visibility: menuStyle ? "visible" : "hidden",
          }}
        >
          <div className="flex-none border-b border-line p-2">
            <div className="flex h-10 items-center gap-2 rounded-lg border border-line bg-inset px-2.5 focus-within:border-line-strong">
              <Search className="w-3.5 h-3.5 text-ink-400 flex-none" />
              <input
                ref={searchRef}
                value={query}
                onInput={(event) =>
                  setQuery((event.currentTarget as HTMLInputElement).value)
                }
                className="min-w-0 flex-1 bg-transparent text-[13px] text-ink-100 placeholder:text-ink-500 focus:outline-none"
                aria-label={`Search ${providerLabel} skills`}
                placeholder={`Search ${providerLabel} skills`}
              />
            </div>
          </div>

          <div className="min-h-0 space-y-0.5 overflow-y-auto p-1.5 scrollbar-thin">
            {error ? (
              <div className="px-3 py-3 text-[12px] text-accent-red">
                {error}
              </div>
            ) : loading ? (
              <div className="px-3 py-3 text-[12px] text-ink-400">
                Loading skills...
              </div>
            ) : filteredSkills.length === 0 ? (
              <div className="px-3 py-3 text-[12px] text-ink-400">
                {skills.length === 0
                  ? `No ${providerLabel} skills registered`
                  : "No matching skills"}
              </div>
            ) : (
              filteredSkills.map((skill) => {
                const state = stateOf(skill);
                return (
                  <button
                    key={`${skill.source || "skill"}:${skill.name}`}
                    type="button"
                    onClick={() => choose(skill)}
                    disabled={state !== null}
                    aria-disabled={state !== null}
                    title={
                      state === "loaded"
                        ? "Already loaded in this conversation"
                        : state === "selected"
                          ? "Selected for the next message"
                          : undefined
                    }
                    className={`block w-full rounded-lg px-2.5 py-2 text-start ${state ? "cursor-default opacity-60" : "hover:bg-tint-strong focus-visible:bg-tint-strong"}`}
                    role="option"
                    aria-selected={state === "selected"}
                  >
                    <div className="flex items-center gap-2 min-w-0">
                      <span className="truncate text-[13px] font-medium text-ink-100">
                        {skill.name}
                      </span>
                      {skill.source && (
                        <span className="flex-none rounded bg-tint-strong px-1.5 py-0.5 text-[10px] uppercase text-ink-400">
                          {skill.source}
                        </span>
                      )}
                      {state && (
                        <span className="ml-auto flex-none rounded bg-accent-blue/[0.12] px-1.5 py-0.5 text-[10px] text-accent-blue">
                          {state === "loaded" ? "Loaded" : "Selected"}
                        </span>
                      )}
                    </div>
                    {skill.description && (
                      <div className="mt-0.5 line-clamp-2 text-xs leading-4 text-ink-300">
                        {skill.description}
                      </div>
                    )}
                  </button>
                );
              })
            )}
          </div>
        </div>
      )}
    </div>
  );
}
