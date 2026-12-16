import { useStore } from "zustand";
import type { MediaViewerItem } from "@/core/models/workspaceFiles.ts";
import { mediaViewerStore } from "@/core/state/memory/web/mediaViewerStore.web.ts";

/**
 * The media viewer's current item, as a subscription.
 *
 * The store outlives the component tree, so reading it directly from a
 * component would miss every later change. This is the only supported way to
 * read it; opening media is a command and may be dispatched straight at the
 * store from anywhere, including outside a component.
 */
/** Opens media in the viewer; a command, callable from event handlers anywhere. */
export function openMediaViewer(item: MediaViewerItem): void {
  mediaViewerStore.getState().open(item);
}

export function useMediaViewer(): {
  item: MediaViewerItem | null;
  close: () => void;
} {
  const item = useStore(mediaViewerStore, (state) => state.item);
  const close = useStore(mediaViewerStore, (state) => state.close);

  return { item, close };
}
