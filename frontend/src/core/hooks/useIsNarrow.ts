import type { RefObject } from "preact";
import { useEffect, useState } from "preact/hooks";

/** Whether an element is currently narrower than `width` pixels. Measured on
 *  the element, since a docked pane narrows the chat without resizing the
 *  window. */
export function useIsNarrow(
  ref: RefObject<HTMLElement>,
  width: number,
): boolean {
  const [narrow, setNarrow] = useState(false);
  useEffect(() => {
    const element = ref.current;
    if (!element || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(() =>
      setNarrow(element.offsetWidth < width),
    );
    observer.observe(element);
    return () => observer.disconnect();
  }, [ref, width]);
  return narrow;
}
