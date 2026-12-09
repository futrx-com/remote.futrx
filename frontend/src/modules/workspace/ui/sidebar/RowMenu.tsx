import type { ComponentChildren } from "preact";
import { createPortal } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";
import { MoreHorizontal } from "@/core/ui/icons.tsx";

export interface RowMenuItem {
  label: string;
  icon: ComponentChildren;
  danger?: boolean;
  onSelect: (event: Event) => void;
}

const MENU_WIDTH = 184;

/** A row's "more" button. The menu is drawn on <body> so the scrolling list
 *  (and the drawer's transform) cannot clip or offset it. */
export function RowMenu({
  label,
  items,
  class: className = "",
}: {
  label: string;
  items: RowMenuItem[];
  class?: string;
}) {
  const [position, setPosition] = useState<{
    top: number;
    left: number;
  } | null>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const open = position !== null;

  function close(restoreFocus = false) {
    setPosition(null);
    if (restoreFocus) triggerRef.current?.focus();
  }

  useDismissShortcut(() => close(true), { enabled: open });

  useEffect(() => {
    if (!open) return;
    function onPress(event: Event) {
      const target = event.target as Node;
      if (
        !menuRef.current?.contains(target) &&
        !triggerRef.current?.contains(target)
      )
        close();
    }
    const onMove = () => close();
    window.addEventListener("mousedown", onPress);
    window.addEventListener("resize", onMove);
    window.addEventListener("scroll", onMove, true);
    return () => {
      window.removeEventListener("mousedown", onPress);
      window.removeEventListener("resize", onMove);
      window.removeEventListener("scroll", onMove, true);
    };
  }, [open]);

  useLayoutEffect(() => {
    if (open)
      menuRef.current
        ?.querySelector<HTMLButtonElement>("[role=menuitem]")
        ?.focus({ preventScroll: true });
  }, [open]);

  function toggle(event: Event) {
    event.stopPropagation();
    if (open) return close();
    const rect = triggerRef.current!.getBoundingClientRect();
    const height = items.length * 34 + 10;
    const below = rect.bottom + 4 + height <= window.innerHeight;
    setPosition({
      top: below ? rect.bottom + 4 : Math.max(8, rect.top - height - 4),
      left: Math.max(
        8,
        Math.min(rect.left, window.innerWidth - MENU_WIDTH - 8),
      ),
    });
  }

  function onMenuKeyDown(event: KeyboardEvent) {
    if (event.key === "Tab") return close();
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    event.preventDefault();
    const buttons = Array.from(
      menuRef.current!.querySelectorAll<HTMLButtonElement>("[role=menuitem]"),
    );
    const index = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const step = event.key === "ArrowDown" ? 1 : -1;
    buttons[(index + step + buttons.length) % buttons.length]?.focus();
  }

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        onClick={toggle}
        class={`pressable grid h-7 w-7 flex-none place-items-center rounded-lg text-ink-400 hover:bg-tint-strong hover:text-ink-50 ${className} ${open ? "!opacity-100" : ""}`}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        title="More"
      >
        <MoreHorizontal class="h-4 w-4" />
      </button>
      {position &&
        createPortal(
          <div
            ref={menuRef}
            role="menu"
            aria-label={label}
            onKeyDown={onMenuKeyDown}
            class="menu-pop fixed z-[60] rounded-xl border border-line bg-raised p-1 shadow-pop"
            style={{
              top: `${position.top}px`,
              left: `${position.left}px`,
              width: `${MENU_WIDTH}px`,
            }}
          >
            {items.map((item) => (
              <button
                key={item.label}
                type="button"
                role="menuitem"
                onClick={(event) => {
                  close();
                  item.onSelect(event);
                }}
                class={`flex h-[34px] w-full items-center gap-2.5 rounded-lg px-2.5 text-left text-[13px]
                      ${item.danger ? "text-accent-red hover:bg-accent-red/10" : "text-ink-100 hover:bg-tint-strong"}`}
              >
                <span class="grid h-4 w-4 place-items-center opacity-80">
                  {item.icon}
                </span>
                {item.label}
              </button>
            ))}
          </div>,
          document.body,
        )}
    </>
  );
}
