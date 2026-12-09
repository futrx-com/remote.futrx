export function BrowserResizeHandle({
  resizing,
  onPointerDown,
}: {
  resizing: boolean;
  onPointerDown: (event: PointerEvent) => void;
}) {
  return (
    <button
      type="button"
      onPointerDown={onPointerDown}
      class="pane-resize-handle hidden sm:block"
      data-resizing={resizing ? "true" : "false"}
      title="Resize browser preview"
      aria-label="Resize browser preview"
    />
  );
}
