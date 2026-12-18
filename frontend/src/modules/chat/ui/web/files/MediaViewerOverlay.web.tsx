import type { SyntheticEvent } from "react";
import { ZoomViewport } from "@/modules/chat/ui/web/files/ZoomViewport.web.tsx";
import type { MediaViewerItem } from "@/core/models/workspaceFiles.ts";
import { useMediaViewer } from "@/modules/chat/hooks/useMediaViewer.ts";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";
import { Download, ExternalLink, X } from "@/core/ui/web/icons.web.tsx";
import { SafeArea } from "@/core/ui/web/SafeArea.web.tsx";

// Full-screen host for the in-app media viewer. Mounted once per chat view;
// renders whatever mediaViewerStore currently holds. The SafeArea root keeps
// the header — including the close button — clear of the device notch and
// status bar in the PWA, where the fixed overlay sits on the raw viewport.
export function MediaViewerOverlay() {
  const { item, close } = useMediaViewer();

  useDismissShortcut(close, { enabled: item !== null });

  if (!item) return null;

  return (
    <SafeArea
      edges={["left", "right", "bottom"]}
      className="media-viewer safe-top fixed inset-0 z-[70] bg-black/65 backdrop-blur-[2px] flex flex-col"
      role="dialog"
      aria-modal="true"
      aria-label={item.name}
      onClick={() => close()}
    >
      <header
        className="mobile-fixed-header flex-none flex justify-end items-center gap-1.5 p-3"
        onClick={(event) => event.stopPropagation()}
      >
        <a
          href={item.url}
          target="_blank"
          rel="noopener noreferrer"
          className="size-9 rounded-full bg-neutral-800/95 hover:bg-neutral-700 text-white grid place-items-center"
          title="Open in new tab"
          aria-label="Open media in new tab"
        >
          <ExternalLink className="w-4 h-4" />
        </a>
        <a
          href={item.url}
          download={item.name}
          className="size-9 rounded-full bg-neutral-800/95 hover:bg-neutral-700 text-white grid place-items-center"
          title={`Download ${item.name}`}
          aria-label={`Download ${item.name}`}
        >
          <Download className="w-4 h-4" />
        </a>
        <button
          type="button"
          className="size-9 rounded-full bg-neutral-800/95 hover:bg-neutral-700 text-white grid place-items-center"
          aria-label="Close media viewer"
          title="Close viewer"
          onClick={close}
        >
          <X className="size-4" />
        </button>
      </header>

      <div className="flex-1 min-h-0 flex items-center justify-center px-3 pb-12">
        <MediaContent item={item} />
      </div>
    </SafeArea>
  );
}

function MediaContent({ item }: { item: MediaViewerItem }) {
  const stop = (event: SyntheticEvent) => event.stopPropagation();
  switch (item.kind) {
    case "image":
      return (
        <ZoomViewport key={item.url}>
          <img
            src={item.url}
            alt={item.name}
            className="max-w-full max-h-full object-contain rounded-2xl shadow-2xl"
            onClick={stop}
          />
        </ZoomViewport>
      );
    case "video":
      return (
        <video
          src={item.url}
          controls
          autoPlay
          playsInline
          className="w-full h-full object-contain rounded-2xl shadow-2xl bg-black"
          onClick={stop}
        />
      );
    case "audio":
      return (
        <div
          className="w-[440px] max-w-[86vw] rounded-lg border border-line bg-surface p-4 shadow-2xl"
          onClick={stop}
        >
          <div
            className="mb-3 truncate text-[13px] text-ink-100"
            title={item.name}
          >
            {item.name}
          </div>
          <audio src={item.url} controls autoPlay className="w-full" />
        </div>
      );
    case "pdf":
      return (
        <iframe
          src={item.url}
          title={item.name}
          className="w-[920px] max-w-[92vw] h-full min-h-0 rounded-md bg-white shadow-2xl"
          onClick={stop}
        />
      );
  }
}
