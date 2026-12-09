export function ExtensionDrawerResizeHandle({
  title,
  resizing,
  onPointerDown,
}: {
  title: string;
  resizing: boolean;
  onPointerDown: (event: PointerEvent) => void;
}) {
  return (
    <button
      type="button"
      onPointerDown={onPointerDown}
      class="pane-resize-handle hidden sm:block"
      data-resizing={resizing ? "true" : "false"}
      title={`Drag to resize ${title}`}
      aria-label={`Resize ${title}`}
    />
  );
}
