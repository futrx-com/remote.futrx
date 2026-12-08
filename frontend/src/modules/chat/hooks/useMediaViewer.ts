import { useStore } from "zustand";
import type { MediaViewerItem } from "@/modules/chat/models/files.ts";
import { mediaViewerStore } from "@/modules/chat/state/memory/mediaViewerStore.ts";

/**
 * The media viewer's current item, as a subscription.
 *
 * The store outlives the component tree, so reading it directly from a
 * component would miss every later change. This is the only supported way to
 * read it; opening media is a command and may be dispatched straight at the
 * store from anywhere, including outside a component.
 */
export function useMediaViewer(): {
  item: MediaViewerItem | null;
  close: () => void;
} {
  const item = useStore(mediaViewerStore, (state) => state.item);
  const close = useStore(mediaViewerStore, (state) => state.close);

  return { item, close };
}
