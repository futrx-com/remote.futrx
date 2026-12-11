import { useSurfaceShortcuts } from "@/modules/chat/hooks/useSurfaceShortcuts.ts";
import type { ComponentChildren } from "preact";
import { useEffect, useRef } from "preact/hooks";
import type { SurfaceOption } from "@/modules/chat/models/surface.ts";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";
import { X } from "@/core/ui/icons.tsx";

/**
 * "Open a surface": everything that can dock beside the chat, in one list. With
 * the panel focused, a surface's letter opens it.
 */
export function SurfaceLauncher({
  surfaces,
  onClose,
}: {
  surfaces: (SurfaceOption & { icon: ComponentChildren; onOpen: () => void })[];
  onClose: () => void;
}) {
  const { surfaceShortcutService } = useSurfaceShortcuts();
  const panelRef = useRef<HTMLElement>(null);
  const keys = surfaceShortcutService.assign(surfaces);
  useDismissShortcut(onClose);
  useEffect(() => panelRef.current?.focus({ preventScroll: true }), []);

  function onKeyDown(event: KeyboardEvent) {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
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
      tabIndex={-1}
      onKeyDown={onKeyDown}
      aria-label="Open a surface"
      class="workspace-surfaces-launcher relative flex h-full w-full flex-none flex-col border-l border-line bg-canvas focus:outline-none md:w-[22rem]"
    >
      <div class="workspace-pane-header surface-header justify-end !border-b-0">
        <button
          type="button"
          data-workspace-pane-close
          onClick={onClose}
          class="pressable grid h-8 w-8 place-items-center rounded-lg text-ink-400 hover:bg-tint-strong hover:text-ink-50"
          aria-label="Close surfaces"
        >
          <X class="h-4 w-4" />
        </button>
      </div>
      <div class="flex min-h-0 flex-1 flex-col justify-center overflow-y-auto px-8 pb-16">
        <h2 class="mb-3 text-center text-[15px] font-semibold tracking-[-0.01em] text-ink-50">
          Open a surface
        </h2>
        {surfaces.length === 0 && (
          <p class="text-center text-[13px] text-ink-400">
            No surfaces are available for this chat.
          </p>
        )}
        <ul class="space-y-1">
          {surfaces.map((surface) => (
            <li key={surface.id}>
              <button
                type="button"
                onClick={surface.onOpen}
                aria-keyshortcuts={keys.get(surface.id)}
                class="pressable flex h-11 w-full items-center gap-3.5 rounded-xl px-3 text-left text-[14px] text-ink-100 hover:bg-tint-strong"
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
    </aside>
  );
}
