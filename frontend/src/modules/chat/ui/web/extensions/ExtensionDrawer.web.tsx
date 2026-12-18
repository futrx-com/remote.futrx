import type { CSSProperties } from "react";
import type { PointerEvent as ReactPointerEvent } from "react";
import { useExtensionDrawerContext } from "@/modules/chat/hooks/useExtensionDrawerContext.ts";
import { useExtensionDrawerState } from "@/modules/chat/hooks/useExtensionDrawerState.ts";
// Hosts one drawer an application registered with `remote.ui.registerDrawer`.
// The pane, its header and its resize handle belong to the SPA; the application
// only draws into the body, with DOM APIs, as it does in a slot.

import { useEffect, useRef, useState } from "react";
import type {
  ExtensionDrawerAction,
  ExtensionDrawerContribution,
  ExtensionDrawerStatus,
  ExtensionDrawerTarget,
} from "@/modules/applications/models/extension.ts";
import { EXTENSION_DRAWER_WIDTH } from "@/modules/applications/constants/extensions.ts";
import { useExtensionDrawerWidth } from "@/modules/chat/hooks/useDrawerWidth.ts";

import { Loader } from "@/core/ui/web/icons.web.tsx";
import { ExtensionDrawerResizeHandle } from "@/modules/chat/ui/web/extensions/ExtensionDrawerResizeHandle.web.tsx";
import { CloseButton } from "@/core/ui/web/CloseButton.web.tsx";

export function ExtensionDrawer({
  drawer,
  target,
  projectSlug,
  open,
  onClose,
}: {
  drawer: ExtensionDrawerContribution;
  target: ExtensionDrawerTarget;
  projectSlug?: string;
  open: boolean;
  onClose: () => void;
}) {
  const { extensionDrawerState } = useExtensionDrawerState();

  const { chatId, projectId, cwd } = target;
  // Keep the body mounted for this chat once it has been opened, so whatever
  // the application is running in it survives closing and reopening the pane.
  // It is only torn down when the chat changes.
  const [openedChatId, setOpenedChatId] = useState<string | null>(() =>
    open ? chatId : null,
  );
  const [status, setStatus] = useState<ExtensionDrawerStatus | null>(null);
  const [actions, setActions] = useState<ExtensionDrawerAction[]>([]);
  const { projectPreviewUrl } = useExtensionDrawerContext(projectSlug);
  const [width, setWidth] = useExtensionDrawerWidth(drawer.id, (stored) =>
    extensionDrawerState.storedWidth(stored, drawer),
  );
  const [resizing, setResizing] = useState(false);
  const asideRef = useRef<HTMLElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  const mounted = openedChatId === chatId;

  useEffect(() => {
    if (open) {
      setOpenedChatId(chatId);
      return;
    }
    setOpenedChatId((current) => (current === chatId ? current : null));
  }, [chatId, open]);

  useEffect(() => {
    const body = bodyRef.current;
    if (!mounted || !body) return;
    let disposed = false;
    let cleanup: void | (() => void);
    // An application that throws while mounting loses its own body and
    // nothing else: the pane and the chat beside it must still paint.
    try {
      cleanup = drawer.mount(body, {
        chatId,
        projectId,
        cwd,
        projectPreviewUrl,
        setStatus: (next) => {
          if (!disposed)
            setStatus(next ? { label: next.label, active: next.active } : null);
        },
        setActions: (next) => {
          if (!disposed) setActions(extensionDrawerState.validActions(next));
        },
      });
    } catch (error) {
      console.error("[extensions] drawer mount failed", drawer.id, error);
    }
    return () => {
      disposed = true;
      try {
        if (typeof cleanup === "function") cleanup();
      } catch (error) {
        console.error("[extensions] drawer cleanup failed", drawer.id, error);
      }
      body.replaceChildren();
      setStatus(null);
      setActions([]);
    };
  }, [drawer, mounted, chatId, projectId, projectSlug, cwd]);

  // Keep the pane within the container as the viewport changes, always leaving
  // room for the chat beside it.
  useEffect(() => {
    if (!open) return;
    function clampToContainer() {
      const bounds = asideRef.current?.parentElement?.getBoundingClientRect();
      if (!bounds) return;
      const available = extensionDrawerState.availableWidth(
        bounds.width,
        drawer.minWidth,
      );
      setWidth((current) =>
        extensionDrawerState.clampWidth(current, drawer.minWidth, available),
      );
    }
    clampToContainer();
    window.addEventListener("resize", clampToContainer);
    return () => window.removeEventListener("resize", clampToContainer);
  }, [open, drawer.minWidth]);

  function handleResizeStart(event: ReactPointerEvent) {
    if (event.button !== 0) return;
    event.preventDefault();
    setResizing(true);

    const previousCursor = document.body.style.cursor;
    const previousUserSelect = document.body.style.userSelect;
    document.body.style.cursor = "col-resize";
    document.body.style.userSelect = "none";

    function finishResize() {
      setResizing(false);
      document.body.style.cursor = previousCursor;
      document.body.style.userSelect = previousUserSelect;
      window.removeEventListener("pointermove", resize);
      window.removeEventListener("pointerup", finishResize);
      window.removeEventListener("pointercancel", finishResize);
    }

    function resize(moveEvent: PointerEvent) {
      const bounds = asideRef.current?.parentElement?.getBoundingClientRect();
      if (!bounds) return;
      const available = extensionDrawerState.availableWidth(
        bounds.width,
        drawer.minWidth,
      );
      // Dragging the left edge: width grows as the pointer moves left.
      const next = bounds.right - moveEvent.clientX;
      setWidth(
        extensionDrawerState.clampWidth(next, drawer.minWidth, available),
      );
    }

    window.addEventListener("pointermove", resize, { passive: false });
    window.addEventListener("pointerup", finishResize);
    window.addEventListener("pointercancel", finishResize);
  }

  return (
    <aside
      ref={asideRef}
      id={extensionDrawerState.paneElementId(drawer.id)}
      className={`workspace-pane workspace-extension-pane absolute inset-y-0 right-0 md:relative z-20 h-full flex-none overflow-hidden bg-canvas border-l border-line
              ${resizing ? "transition-none" : "md:motion-safe:transition-[width,opacity] md:motion-safe:duration-200 md:ease-out"}
              ${open ? "opacity-100" : "opacity-0 md:border-l-0 pointer-events-none"}`}
      style={
        {
          "--workspace-extension-width": `${width}px`,
          "--workspace-extension-content-width": `${width}px`,
          "--workspace-extension-max-width": `max(${drawer.minWidth}px, calc(100% - ${EXTENSION_DRAWER_WIDTH.minChat}px))`,
        } as CSSProperties
      }
      inert={!open}
      aria-hidden={!open}
      aria-label={drawer.title}
    >
      <ExtensionDrawerResizeHandle
        title={drawer.title}
        resizing={resizing}
        onPointerDown={handleResizeStart}
      />
      <div
        className={`h-full min-h-0 w-full flex flex-col md:motion-safe:transition-transform md:motion-safe:duration-200 md:ease-out ${open ? "" : "md:translate-x-full"}`}
      >
        <header className="workspace-pane-header surface-header mobile-fixed-header">
          <div className="surface-tab">
            <span
              aria-hidden="true"
              className="grid h-3.5 w-3.5 flex-none place-items-center [&>svg]:h-full [&>svg]:w-full"
              dangerouslySetInnerHTML={{ __html: drawer.icon }}
            />
            <h2 className="truncate">{drawer.title}</h2>
            {status && status.active !== undefined && (
              <span
                className={`h-1.5 w-1.5 flex-none rounded-full ${status.active ? "bg-accent-green" : "bg-ink-400"}`}
              />
            )}
          </div>
          <div className="surface-status truncate" title={status?.label}>
            {status?.label}
          </div>
          {actions.map((action) => (
            <button
              key={action.id}
              type="button"
              onClick={() => runAction(drawer.id, action)}
              disabled={action.disabled || action.busy}
              className="surface-action"
              title={action.label}
              aria-label={action.label}
            >
              {action.busy ? (
                <Loader className="w-4 h-4 animate-spin" />
              ) : (
                <span
                  aria-hidden="true"
                  className="grid h-4 w-4 place-items-center [&>svg]:h-full [&>svg]:w-full"
                  dangerouslySetInnerHTML={{ __html: action.icon }}
                />
              )}
            </button>
          ))}
          <CloseButton
            onClick={onClose}
            className="surface-action"
            title={`Close ${drawer.title}`}
            label={`Close ${drawer.title}`}
            data-workspace-pane-close
            size="lg"
            tone="framed"
          />
        </header>

        {/* An <iframe> in the body would swallow the drag's pointer events. */}
        <div
          ref={bodyRef}
          className={`workspace-extension-body relative flex-1 min-h-0 ${resizing ? "pointer-events-none" : ""}`}
        />
      </div>
    </aside>
  );
}

// An application's click handler that throws must not take the pane down.
function runAction(drawerId: string, action: ExtensionDrawerAction) {
  try {
    action.onClick();
  } catch (error) {
    console.error(
      "[extensions] drawer action failed",
      drawerId,
      action.id,
      error,
    );
  }
}
