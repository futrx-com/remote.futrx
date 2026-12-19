import { type ReactNode, useState } from "react";
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Plus,
  RotateCcw,
} from "@/core/ui/mobile/icons.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";

const clampScale = (scale: number) => Math.min(8, Math.max(0.25, scale));

export function ZoomViewport({
  children,
  diagram,
}: {
  children: ReactNode;
  diagram?: "inline" | "fullscreen";
}) {
  const [view, setView] = useState({ x: 0, y: 0, scale: 1 });
  const pan = (dx: number, dy: number) =>
    setView((current) => ({
      ...current,
      x: current.x + dx,
      y: current.y + dy,
    }));
  const zoom = (factor: number) =>
    setView((current) => ({
      ...current,
      scale: clampScale(current.scale * factor),
    }));

  function control(
    label: string,
    icon: ReactNode,
    action: () => void,
    disabled = false,
  ) {
    return (
      <Button
        label={label}
        disabled={disabled}
        onClick={action}
        className="h-9 w-9 items-center justify-center rounded-md border border-line bg-surface text-ink-100"
      >
        {icon}
      </Button>
    );
  }
  return (
    <Div className="relative min-h-0 w-full flex-1">
      <Div className="min-h-0 flex-1 overflow-hidden">
        <Div
          className="h-full w-full items-center justify-center"
          style={{
            transform: [
              { translateX: view.x },
              { translateY: view.y },
              { scale: view.scale },
            ],
          }}
        >
          {children}
        </Div>
      </Div>
      {diagram && (
        <Div className="flex-row flex-wrap items-center justify-center gap-1 p-2">
          {control(
            "Pan up",
            <IcoOf as={ChevronDown} className="h-4 w-4 rotate-180" />,
            () => pan(0, 48),
          )}
          {control(
            "Zoom in",
            <IcoOf as={Plus} className="h-4 w-4" />,
            () => zoom(1.25),
            view.scale >= 8,
          )}
          {control(
            "Pan left",
            <IcoOf as={ChevronLeft} className="h-4 w-4" />,
            () => pan(48, 0),
          )}
          {control(
            "Reset view",
            <IcoOf as={RotateCcw} className="h-4 w-4" />,
            () => setView({ x: 0, y: 0, scale: 1 }),
          )}
          {control(
            "Pan right",
            <IcoOf as={ChevronRight} className="h-4 w-4" />,
            () => pan(-48, 0),
          )}
          {control(
            "Pan down",
            <IcoOf as={ChevronDown} className="h-4 w-4" />,
            () => pan(0, -48),
          )}
          {control(
            "Zoom out",
            <Span className="text-lg leading-none">−</Span>,
            () => zoom(0.8),
            view.scale <= 0.25,
          )}
        </Div>
      )}
    </Div>
  );
}
