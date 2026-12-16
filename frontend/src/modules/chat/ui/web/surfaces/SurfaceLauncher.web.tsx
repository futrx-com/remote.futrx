import { useSurfaceShortcuts } from "@/modules/chat/hooks/web/useSurfaceShortcuts.web.ts";
import type { ComponentChildren } from "preact";
import { useEffect, useRef } from "preact/hooks";
import type { SurfaceOption } from "@/modules/chat/models/web/surface.web.ts";
import { useDismissShortcut } from "@/core/hooks/web/useDismissShortcut.web.ts";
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
  surfaces: (SurfaceOption & { icon: ComponentChildren; onOpen: () => void })[];
  onClose: () => void;
}) {
  const { surfaceShortcutService } = useSurfaceShortcuts();
  const panelRef = useRef<HTMLElement>(null);
  const keys = surfaceShortcutService.assign(surfaces);
  useDismissShortcut(onClose, { enabled: open });
  useEffect(() => {
    if (open) panelRef.current?.focus({ preventScroll: true });
  }, [open]);

  function onKeyDown(event: KeyboardEvent) {
    if (
      event.isComposing ||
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
      class="workspace-surfaces-launcher absolute inset-y-0 right-0 z-20 md:relative flex h-full w-full flex-none flex-col border-l border-line bg-canvas focus:outline-none md:w-[22rem]"
    >
      <div class="workspace-pane-header surface-header mobile-fixed-header justify-end !border-b-0">
        <button
          type="button"
          data-workspace-pane-close
          onClick={onClose}
          class="pressable grid size-11 md:size-8 place-items-center rounded-lg text-ink-400 hover:bg-tint-strong hover:text-ink-50"
          aria-label="Close surfaces"
        >
          <X class="h-4 w-4" />
        </button>
      </div>
      <div class="flex min-h-0 flex-1 flex-col overflow-y-auto overscroll-contain px-8 pb-16 scrollbar-thin">
        <div class="my-auto flex-none">
          <h2 class="mb-3 text-center text-[15px] font-semibold tracking-[-0.01em] text-ink-50">
            Open a surface
          </h2>
          <ul class="space-y-1">
            {surfaces.map((surface) => (
              <li key={surface.id}>
                <button
                  type="button"
                  onClick={surface.onOpen}
                  aria-keyshortcuts={keys.get(surface.id)}
                  class="pressable flex h-11 w-full items-center gap-3.5 rounded-xl px-3 text-start text-[14px] text-ink-100 hover:bg-tint-strong"
                >
                  <span class="grid h-[18px] w-[18px] flex-none place-items-center text-ink-200">
                    {surface.icon}
                  </span>
                  <span class="min-w-0 flex-1 truncate">{surface.label}</span>
                  {keys.has(surface.id) && (
                    <kbd
                      class="grid h-6 w-6 flex-none place-items-center rounded-md bg-tint font-sans text-[12px] text-ink-400"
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
