import { type ReactNode } from "react";
import { useZoomViewport } from "@/modules/chat/hooks/useZoomViewport.web.ts";
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Plus,
  RotateCcw,
} from "@/core/ui/web/icons.web.tsx";

export function ZoomViewport({
  children,
  diagram,
}: {
  children: ReactNode;
  diagram?: "inline" | "fullscreen";
}) {
  const { view, surface, surfaceEvents, pan, zoom, reset, setScale } =
    useZoomViewport(diagram);

  // The arrows move the viewport, so the diagram translates the other way.
  function panViewport(dx: number, dy: number) {
    pan(-dx, -dy);
  }

  function control(
    label: string,
    icon: ReactNode,
    action: () => void,
    disabled = false,
  ) {
    return (
      <button
        type="button"
        className="grid size-8 max-md:size-9 place-items-center rounded-md border border-line bg-surface text-ink-100 shadow-sm hover:bg-tint-strong disabled:opacity-50"
        title={label}
        aria-label={label}
        disabled={disabled}
        onClick={action}
      >
        {icon}
      </button>
    );
  }
  return (
    <div
      dir="ltr"
      className="relative flex h-full min-h-0 w-full flex-col"
      onClick={(e) => {
        if (diagram) e.stopPropagation();
      }}
    >
      <div
        ref={surface}
        style={{ touchAction: diagram === "inline" ? "pan-y" : "none" }}
        className="min-h-0 flex-1 overflow-hidden cursor-grab active:cursor-grabbing select-none"
        {...surfaceEvents}
      >
        <div
          className="pointer-events-none flex h-full w-full items-center justify-center"
          style={{
            transform: `translate(${view.x}px,${view.y}px) scale(${view.scale})`,
          }}
        >
          {children}
        </div>
      </div>
      {!diagram ? (
        <div
          className="absolute -top-12 right-[126px] flex h-9 items-center rounded-full bg-neutral-800/95 text-white hover:bg-neutral-700"
          onClick={(e) => e.stopPropagation()}
        >
          <select
            aria-label="Image zoom"
            className="h-full cursor-pointer appearance-none rounded-full bg-transparent pl-3 pr-7 text-sm"
            value={view.scale}
            onChange={(e) => setScale(Number(e.currentTarget.value))}
          >
            {[0.25, 0.5, 0.75, 1, 1.25, 1.5, 2, 3, 4, 8].map((scale) => (
              <option className="bg-neutral-800" value={scale}>
                {scale === 1 ? "Fit" : scale * 100 + "%"}
              </option>
            ))}
          </select>
          <ChevronDown className="pointer-events-none absolute right-2 size-3.5" />
        </div>
      ) : (
        <div className="flex flex-none flex-wrap items-center justify-center gap-1 p-2 md:absolute md:bottom-1 md:right-1 md:grid md:grid-cols-3">
          <span className="hidden md:block" />
          {control(
            "Pan up",
            <ChevronDown className="size-4 rotate-180" />,
            () => panViewport(0, -48),
          )}
          {control(
            "Zoom in",
            <Plus className="size-4" />,
            () => zoom(1.25),
            view.scale >= 8,
          )}
          {control("Pan left", <ChevronLeft className="size-4" />, () =>
            panViewport(-48, 0),
          )}
          {control("Reset view", <RotateCcw className="size-4" />, reset)}
          {control("Pan right", <ChevronRight className="size-4" />, () =>
            panViewport(48, 0),
          )}
          <span className="hidden md:block" />
          {control("Pan down", <ChevronDown className="size-4" />, () =>
            panViewport(0, 48),
          )}
          {control(
            "Zoom out",
            <span className="text-lg leading-none">−</span>,
            () => zoom(0.8),
            view.scale <= 0.25,
          )}
        </div>
      )}
    </div>
  );
}
