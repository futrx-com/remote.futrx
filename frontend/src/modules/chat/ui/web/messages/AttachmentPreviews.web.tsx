import { MediaPreview } from "@/modules/chat/ui/web/files/MediaPreview.web.tsx";
import { useFile } from "@/core/hooks/web/useFile.web.ts";
import { useWorkspaceLink } from "@/modules/chat/hooks/web/useWorkspaceLink.web.ts";
import type { ComponentChildren } from "preact";
import type { MediaKind } from "@/core/models/workspaceFiles.ts";
import { openMediaViewer } from "@/modules/chat/hooks/web/useMediaViewer.web.ts";

import { API_ROUTES, isChatMediaOpenUrl } from "@/core/constants/routes.ts";

import { useWorkspaceFileUrl } from "@/modules/applications/hooks/web/useWorkspaceFileUrl.web.ts";
import { File as FileIcon } from "@/core/ui/web/icons.web.tsx";

export function AttachmentPreviews({
  paths,
  chatId,
  cwd,
}: {
  paths: string[];
  chatId?: string;
  cwd?: string;
}) {
  if (!paths.length) return null;
  return (
    <div
      class="flex max-w-full flex-wrap gap-2 mt-1"
      data-testid="attachment-previews"
    >
      {paths.map((path, index) => (
        <AttachmentPreview
          key={`${path}-${index}`}
          path={path}
          chatId={chatId}
          cwd={cwd}
        />
      ))}
    </div>
  );
}

function AttachmentPreview({
  path,
  chatId,
  cwd,
}: {
  path: string;
  chatId?: string;
  cwd?: string;
}) {
  const { fileService } = useFile();

  const name = path.split("/").pop() || path;
  const mediaKind = chatId ? fileService.viewableMediaKind(name) : null;
  if ((mediaKind === "image" || mediaKind === "video") && chatId) {
    return (
      <MediaPreview
        title={path}
        name={name}
        url={API_ROUTES.chats.mediaOpen(chatId, path)}
        kind={mediaKind}
        attachment
      />
    );
  }
  return (
    <AttachmentFile
      path={path}
      name={name}
      chatId={chatId}
      cwd={cwd}
      mediaKind={mediaKind}
    />
  );
}

function AttachmentFile({
  path,
  name,
  chatId,
  cwd,
  mediaKind,
}: {
  path: string;
  name: string;
  chatId?: string;
  cwd?: string;
  mediaKind: MediaKind | null;
}) {
  const { internalPathOpenUrl } = useWorkspaceLink();

  // Picks the installed file opener or the chat download URL for workspace
  // paths; otherwise shows the bare path as a label.
  const openFileUrl = useWorkspaceFileUrl();
  const internalUrl = internalPathOpenUrl(path, { chatId, cwd, openFileUrl });
  const label: ComponentChildren = (
    <span class="flex items-center gap-1.5 min-w-0">
      <FileIcon class="w-3.5 h-3.5 text-accent-blue flex-none" />
      <span class="truncate max-w-[180px] text-ink-100">{name}</span>
    </span>
  );
  if (internalUrl) {
    return (
      <a
        href={internalUrl}
        onClick={(event) => {
          // Viewable media plays in the in-app viewer; modified clicks keep
          // the browser's default so the file can still open in a new tab.
          if (!mediaKind || !isChatMediaOpenUrl(internalUrl)) return;
          if (
            event.button !== 0 ||
            event.metaKey ||
            event.ctrlKey ||
            event.shiftKey ||
            event.altKey
          )
            return;
          event.preventDefault();
          openMediaViewer({ url: internalUrl, name, kind: mediaKind });
        }}
        class="group flex items-center gap-1.5 bg-surface border border-line rounded-md px-2 py-1.5 text-xs min-h-10 hover:bg-tint-strong transition-colors"
        title={path}
      >
        {label}
      </a>
    );
  }
  return (
    <div
      class="flex items-center gap-1.5 bg-surface border border-line rounded-md px-2 py-1.5 text-xs min-h-10"
      title={path}
    >
      {label}
    </div>
  );
}
