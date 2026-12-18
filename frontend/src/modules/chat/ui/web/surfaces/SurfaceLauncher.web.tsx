import type { KeyboardEvent as ReactKeyboardEvent } from "react";
import { useSurfaceShortcuts } from "@/modules/chat/hooks/useSurfaceShortcuts.ts";
import { type ReactNode } from "react";
import { useEffect, useRef } from "react";
import type { SurfaceOption } from "@/modules/chat/models/surface.ts";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";
import { X } from "@/core/ui/web/icons.web.tsx";

/**
 * "Open a surface": everything that can dock beside the chat, in one list. With
 * the panel focused, a surface's letter opens it.
 */
export function SurfaceLauncher({
  open,
  surfaces,
  onClose,
}: {
  open: boolean;
  surfaces: (SurfaceOption & { icon: ReactNode; onOpen: () => void })[];
  onClose: () => void;
}) {
  const { surfaceShortcutService } = useSurfaceShortcuts();
  const panelRef = useRef<HTMLElement>(null);
  const keys = surfaceShortcutService.assign(surfaces);
  useDismissShortcut(onClose, { enabled: open });
  useEffect(() => {
    if (open) panelRef.current?.focus({ preventScroll: true });
  }, [open]);

  function onKeyDown(event: ReactKeyboardEvent) {
    if (
      event.nativeEvent.isComposing ||
      event.repeat ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey
    )
      return;
    const match = surfaces.find(
      (surface) => keys.get(surface.id) === event.key.toUpperCase(),
    );
    if (!match) return;
    event.preventDefault();
    match.onOpen();
  }

  return (
    <aside
      ref={panelRef}
      id="workspace-surfaces-pane"
      aria-hidden={!open}
      inert={!open}
      tabIndex={-1}
      onKeyDown={onKeyDown}
      aria-label="Open a surface"
      className="workspace-surfaces-launcher absolute inset-y-0 right-0 z-20 md:relative flex h-full w-full flex-none flex-col border-l border-line bg-canvas focus:outline-none md:w-[22rem]"
    >
      <div className="workspace-pane-header surface-header mobile-fixed-header justify-end !border-b-0">
        <button
          type="button"
          data-workspace-pane-close
          onClick={onClose}
          className="pressable grid size-11 md:size-8 place-items-center rounded-lg text-ink-400 hover:bg-tint-strong hover:text-ink-50"
          aria-label="Close surfaces"
        >
          <X className="h-4 w-4" />
        </button>
      </div>
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto overscroll-contain px-8 pb-16 scrollbar-thin">
        <div className="my-auto flex-none">
          <h2 className="mb-3 text-center text-[15px] font-semibold tracking-[-0.01em] text-ink-50">
            Open a surface
          </h2>
          <ul className="space-y-1">
            {surfaces.map((surface) => (
              <li key={surface.id}>
                <button
                  type="button"
                  onClick={surface.onOpen}
                  aria-keyshortcuts={keys.get(surface.id)}
                  className="pressable flex h-11 w-full items-center gap-3.5 rounded-xl px-3 text-start text-[14px] text-ink-100 hover:bg-tint-strong"
                >
                  <span className="grid h-[18px] w-[18px] flex-none place-items-center text-ink-200">
                    {surface.icon}
                  </span>
                  <span className="min-w-0 flex-1 truncate">
                    {surface.label}
                  </span>
                  {keys.has(surface.id) && (
                    <kbd
                      className="grid h-6 w-6 flex-none place-items-center rounded-md bg-tint font-sans text-[12px] text-ink-400"
                      aria-hidden="true"
                    >
                      {keys.get(surface.id)}
                    </kbd>
                  )}
                </button>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </aside>
  );
}
