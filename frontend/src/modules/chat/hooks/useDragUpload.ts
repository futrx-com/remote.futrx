import { useEffect, useRef, useState } from "preact/hooks";

export function useDragUpload(onFiles: (files: File[]) => void) {
  const [dragging, setDragging] = useState(false);
  const dropRef = useRef<HTMLDivElement>(null);
  const dragCounter = useRef(0);

  useEffect(() => {
    function overChat(event: DragEvent) {
      return (
        event.target instanceof Node &&
        !!dropRef.current?.contains(event.target)
      );
    }

    function onDragEnter(event: DragEvent) {
      if (!hasFiles(event)) return;
      event.preventDefault();
      dragCounter.current++;
      setDragging(overChat(event));
    }

    function onDragOver(event: DragEvent) {
      if (!hasFiles(event)) return;
      event.preventDefault();
      const inside = overChat(event);
      setDragging(inside);
      event.dataTransfer!.dropEffect = inside ? "copy" : "none";
    }

    function onDragLeave(event: DragEvent) {
      if (!hasFiles(event)) return;
      dragCounter.current = Math.max(0, dragCounter.current - 1);
      if (dragCounter.current === 0) setDragging(false);
    }

    function onDrop(event: DragEvent) {
      if (!event.dataTransfer) return;
      const files = Array.from(event.dataTransfer.files);
      if (!files.length && !hasFiles(event)) return;
      event.preventDefault();
      dragCounter.current = 0;
      setDragging(false);
      if (files.length && overChat(event)) onFiles(files);
    }

    window.addEventListener("dragenter", onDragEnter);
    window.addEventListener("dragover", onDragOver);
    window.addEventListener("dragleave", onDragLeave);
    window.addEventListener("drop", onDrop);
    return () => {
      window.removeEventListener("dragenter", onDragEnter);
      window.removeEventListener("dragover", onDragOver);
      window.removeEventListener("dragleave", onDragLeave);
      window.removeEventListener("drop", onDrop);
    };
  }, [onFiles]);

  return { dragging, dropRef };
}

function hasFiles(event: DragEvent): boolean {
  return (
    !!event.dataTransfer &&
    Array.from(event.dataTransfer.types).includes("Files")
  );
}
