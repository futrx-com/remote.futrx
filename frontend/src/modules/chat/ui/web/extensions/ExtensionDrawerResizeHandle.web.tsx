import type { PointerEvent as ReactPointerEvent } from "react";
export function ExtensionDrawerResizeHandle({
  title,
  resizing,
  onPointerDown,
}: {
  title: string;
  resizing: boolean;
  onPointerDown: (event: ReactPointerEvent) => void;
}) {
  return (
    <button
      type="button"
      onPointerDown={onPointerDown}
      className="pane-resize-handle hidden sm:block"
      data-resizing={resizing ? "true" : "false"}
      title={`Drag to resize ${title}`}
      aria-label={`Resize ${title}`}
    />
  );
}
