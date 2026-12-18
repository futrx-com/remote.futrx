import type {
  KeyboardEvent as ReactKeyboardEvent,
  SyntheticEvent,
} from "react";
import { Fragment, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";
import { MoreHorizontal } from "@/core/ui/web/icons.web.tsx";

export interface RowMenuItem {
  label: string;
  icon: ReactNode;
  danger?: boolean;
  /** Something waiting behind this item: a count or a release tag. */
  badge?: string;
  /** Draws a rule above the item, to set it apart from the ones before. */
  separated?: boolean;
  onSelect: (event: SyntheticEvent) => void;
}

const MENU_WIDTH = 184;

/** A menu button: a row's "more" button unless `trigger` says otherwise. The menu is drawn on <body> so the scrolling list
 *  (and the drawer's transform) cannot clip or offset it. */
export function RowMenu({
  label,
  items,
  className = "",
  trigger,
  header,
  openAbove = false,
}: {
  label: string;
  items: RowMenuItem[];
  className?: string;
  /** Replaces the "more" icon; `class` then styles the whole button, and the
   *  menu is at least as wide as it. */
  trigger?: ReactNode;
  /** A caption above the items. */
  header?: string;
  openAbove?: boolean;
}) {
  const [position, setPosition] = useState<{
    top?: number;
    bottom?: number;
    left: number;
    width: number;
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
    const onResize = () => close();
    // Only a scroll that moves the button strands the menu; a transcript
    // scrolling elsewhere on the page must not dismiss it.
    function onScroll(event: Event) {
      if ((event.target as Node).contains(triggerRef.current)) close();
    }
    window.addEventListener("mousedown", onPress);
    window.addEventListener("resize", onResize);
    window.addEventListener("scroll", onScroll, true);
    return () => {
      window.removeEventListener("mousedown", onPress);
      window.removeEventListener("resize", onResize);
      window.removeEventListener("scroll", onScroll, true);
    };
  }, [open]);

  useLayoutEffect(() => {
    if (open)
      menuRef.current
        ?.querySelector<HTMLButtonElement>("[role=menuitem]")
        ?.focus({ preventScroll: true });
  }, [open]);

  function toggle(event: SyntheticEvent) {
    event.stopPropagation();
    if (open) return close();
    const rect = triggerRef.current!.getBoundingClientRect();
    const rowHeight = window.innerWidth < 768 ? 44 : 34;
    const height =
      items.length * rowHeight +
      items.filter((item) => item.separated).length * 9 +
      (header ? 32 : 0) +
      10;
    // The document padding tracks the device safe area, but this menu
    // is fixed to the viewport and needs its own bounds.
    const padding = getComputedStyle(document.documentElement);
    const top = Math.max(8, parseFloat(padding.paddingTop));
    const left = Math.max(8, parseFloat(padding.paddingLeft));
    const right =
      window.innerWidth - Math.max(8, parseFloat(padding.paddingRight));
    const bottom =
      window.innerHeight - Math.max(8, parseFloat(padding.paddingBottom));
    const width = Math.min(
      right - left,
      trigger ? Math.max(MENU_WIDTH, rect.width) : MENU_WIDTH,
    );
    const below = rect.bottom + 4 + height <= bottom;
    setPosition({
      ...(openAbove
        ? { bottom: window.innerHeight - rect.top + 8 }
        : {
            top: below ? rect.bottom + 4 : Math.max(top, rect.top - height - 4),
          }),
      left: Math.max(left, Math.min(rect.left, right - width)),
      width,
    });
  }

  function onMenuKeyDown(event: ReactKeyboardEvent) {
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
        className={
          trigger
            ? className
            : `pressable grid h-7 w-7 flex-none place-items-center rounded-lg text-ink-400 hover:bg-tint-strong hover:text-ink-50 ${className} ${open ? "!opacity-100" : ""}`
        }
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        title={trigger ? label : "More"}
      >
        {trigger ?? <MoreHorizontal className="h-4 w-4" />}
      </button>
      {position &&
        createPortal(
          <div
            ref={menuRef}
            role="menu"
            aria-label={label}
            onKeyDown={onMenuKeyDown}
            className={`${openAbove ? "menu-pop-up" : "menu-pop"} fixed z-[60] overflow-y-auto rounded-xl border border-line bg-raised p-1 shadow-pop`}
            style={{
              top: position.top,
              bottom: position.bottom,
              maxHeight:
                position.bottom === undefined
                  ? `calc(100dvh - ${position.top}px - max(8px, var(--safe-bottom)))`
                  : `calc(100dvh - ${position.bottom}px - max(8px, var(--safe-top)))`,
              left: `${position.left}px`,
              width: `${position.width}px`,
            }}
          >
            {header && (
              <div
                className="h-8 truncate px-2.5 text-xs leading-8 text-ink-400"
                title={header}
              >
                {header}
              </div>
            )}
            {items.map((item) => (
              <Fragment key={item.label}>
                {item.separated && (
                  <div role="separator" className="mx-1 my-1 h-px bg-line" />
                )}
                <button
                  type="button"
                  role="menuitem"
                  onClick={(event) => {
                    close();
                    item.onSelect(event);
                  }}
                  className={`flex h-[34px] w-full items-center gap-2.5 rounded-lg px-2.5 text-left text-[13px] max-md:h-11
                        ${item.danger ? "text-accent-red hover:bg-accent-red/10" : "text-ink-100 hover:bg-tint-strong"}`}
                >
                  <span className="grid h-4 w-4 place-items-center opacity-80">
                    {item.icon}
                  </span>
                  <span className="min-w-0 flex-1 truncate">{item.label}</span>
                  {item.badge && (
                    <span className="max-w-[6rem] truncate rounded-full bg-accent-blue/15 px-2 py-0.5 text-[11px] font-medium text-accent-blue">
                      {item.badge}
                    </span>
                  )}
                </button>
              </Fragment>
            ))}
          </div>,
          document.body,
        )}
    </>
  );
}
