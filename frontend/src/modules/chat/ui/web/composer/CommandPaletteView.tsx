import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";

const PALETTE_MAX_HEIGHT = 308;
const PALETTE_GAP = 8;

interface PalettePosition {
  left: number;
  bottom: number;
  width: number;
  maxHeight: number;
}

export function CommandPaletteView({
  items,
  registeredCount,
  highlighted,
  loading,
  error,
  onChoose,
  onHighlight,
}: {
  items: RegisteredSkill[];
  registeredCount: number;
  highlighted: number;
  loading: boolean;
  error: string;
  onChoose: (skill: RegisteredSkill) => void;
  onHighlight: (index: number) => void;
}) {
  const [position, setPosition] = useState<PalettePosition | null>(null);
  const listRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (items.length === 0) return;
    const list = listRef.current;
    const row = list?.querySelector<HTMLElement>(
      `[data-index="${highlighted}"]`,
    );
    if (!list || !row) return;
    // Scroll only the suggestions. Moving the page can displace the caret
    // while a mobile keyboard is open.
    const bounds = list.getBoundingClientRect();
    const item = row.getBoundingClientRect();
    if (item.top < bounds.top) list.scrollTop += item.top - bounds.top;
    else if (item.bottom > bounds.bottom)
      list.scrollTop += item.bottom - bounds.bottom;
  }, [highlighted, items.length]);

  // Pin to the viewport and keep it above the composer card, mirroring SkillPicker
  // (the thread column has overflow-hidden, so absolute positioning would clip).
  // The bottom edge is anchored to the card's top so the palette grows upward,
  // away from the text being typed, rather than down over it and off-screen.
  useLayoutEffect(() => {
    function place() {
      const card = document.querySelector<HTMLElement>(".codex-composer-card");
      if (!card) return;
      const bounds = card.getBoundingClientRect();
      setPosition({
        left: bounds.left,
        bottom: window.innerHeight - bounds.top + PALETTE_GAP,
        width: Math.min(bounds.width, 540),
        // Never taller than the space above the card: on a short viewport a
        // floor here would push the header off the top of the screen, while a
        // shorter palette still scrolls.
        maxHeight: Math.max(
          0,
          Math.min(PALETTE_MAX_HEIGHT, bounds.top - PALETTE_GAP * 2),
        ),
      });
    }
    place();
    window.addEventListener("resize", place);
    // The card grows as a prompt wraps onto more lines, which moves its top edge.
    const card = document.querySelector<HTMLElement>(".codex-composer-card");
    const observer =
      typeof ResizeObserver === "undefined" ? null : new ResizeObserver(place);
    if (card) observer?.observe(card);
    return () => {
      window.removeEventListener("resize", place);
      observer?.disconnect();
    };
  }, []);

  const left = position?.left ?? 0;
  const bottom = position?.bottom ?? 0;
  const width = position?.width ?? 380;
  const maxHeight = position?.maxHeight ?? PALETTE_MAX_HEIGHT;

  return (
    <div
      className="theme-menu-surface codex-command-palette fixed z-40 flex flex-col overflow-hidden rounded-2xl border border-line-strong bg-raised shadow-pop"
      style={{
        left: `${left}px`,
        bottom: `${bottom}px`,
        width: `${width}px`,
        maxHeight: `${maxHeight}px`,
        visibility: position ? "visible" : "hidden",
      }}
      role="listbox"
      aria-label="Skills"
      data-testid="command-palette"
    >
      <div className="flex flex-none items-center gap-2 border-b border-line px-4 py-2.5 text-xs text-ink-300">
        <span className="font-semibold text-ink-100">Skills</span>
        {!loading && <span className="tabular-nums">{items.length}</span>}
        <span className="ms-auto hidden md:inline">
          Tab to insert · Esc to dismiss
        </span>
      </div>

      <div
        ref={listRef}
        className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-1.5"
      >
        {error ? (
          <div className="px-3 py-3 text-[12px] text-accent-red">{error}</div>
        ) : loading ? (
          <div className="px-3 py-3 text-[12px] text-ink-400">
            Loading skills…
          </div>
        ) : items.length === 0 ? (
          <div className="px-3 py-3 text-[12px] text-ink-400">
            {registeredCount === 0
              ? "No skills available"
              : "No matching skills"}
          </div>
        ) : (
          items.map((skill, index) => (
            <button
              key={`${skill.source || "skill"}:${skill.command || skill.name}`}
              type="button"
              data-index={index}
              tabIndex={-1}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => onChoose(skill)}
              onMouseEnter={() => onHighlight(index)}
              role="option"
              aria-selected={highlighted === index}
              className={`block w-full min-h-11 rounded-xl px-2.5 py-2 text-start ${
                highlighted === index
                  ? "bg-tint-active text-ink-100"
                  : "text-ink-200 hover:bg-tint-strong"
              }`}
            >
              <div className="flex items-center gap-2 min-w-0">
                <span className="truncate text-[13px] font-medium">
                  /{(skill.command || skill.name).replace(/^[/$]+/, "")}
                </span>
                {skill.source && (
                  <span className="ms-auto flex-none text-xs capitalize text-ink-300">
                    {skill.source}
                  </span>
                )}
              </div>
              {skill.description && (
                <div className="mt-0.5 truncate text-xs leading-4 text-ink-300">
                  {skill.description}
                </div>
              )}
            </button>
          ))
        )}
      </div>
    </div>
  );
}
