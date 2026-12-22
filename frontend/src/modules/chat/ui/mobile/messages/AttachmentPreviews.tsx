import { MediaPreview } from "@/modules/chat/ui/mobile/files/MediaPreview.tsx";
import { useFile } from "@/core/hooks/useFile.ts";
import { useWorkspaceLink } from "@/modules/chat/hooks/useWorkspaceLink.ts";
import { type ReactNode } from "react";
import { Linking } from "react-native";
import { useMobileRemote } from "@/core/hooks/useMobileRemote.mobile.ts";
import type { MediaKind } from "@/core/models/workspaceFiles.ts";
import { openMediaViewer } from "@/modules/chat/hooks/useMediaViewer.ts";

import { API_ROUTES, isChatMediaOpenUrl } from "@/core/constants/routes.ts";

import { useWorkspaceFileUrl } from "@/modules/applications/hooks/useWorkspaceFileUrl.ts";
import { File as FileIcon } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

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
    <Div className="flex max-w-full flex-wrap gap-2 mt-1">
      {paths.map((path, index) => (
        <AttachmentPreview
          key={`${path}-${index}`}
          path={path}
          chatId={chatId}
          cwd={cwd}
        />
      ))}
    </Div>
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
  const { origin, endpoint } = useMobileRemote();

  const name = path.split("/").pop() || path;
  const mediaKind = chatId ? fileService.viewableMediaKind(name) : null;
  if ((mediaKind === "image" || mediaKind === "video") && chatId) {
    return (
      <MediaPreview
        name={name}
        url={endpoint(origin(), API_ROUTES.chats.mediaOpen(chatId, path))}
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
  const { origin, endpoint } = useMobileRemote();

  // Picks the installed file opener or the chat download URL for workspace
  // paths; otherwise shows the bare path as a label.
  const openFileUrl = useWorkspaceFileUrl();
  const internalUrl = internalPathOpenUrl(path, { chatId, cwd, openFileUrl });
  const label: ReactNode = (
    <Span className="flex items-center gap-1.5 min-w-0">
      <IcoOf as={FileIcon} className="w-3.5 h-3.5 text-accent-blue flex-none" />
      <Span className="truncate max-w-[180px] text-ink-100">{name}</Span>
    </Span>
  );
  if (internalUrl) {
    return (
      <Button
        onClick={() => {
          // Viewable media plays in the in-app viewer; everything else opens
          // in the browser.
          const url = internalUrl.startsWith("/")
            ? endpoint(origin(), internalUrl)
            : internalUrl;
          if (mediaKind && isChatMediaOpenUrl(internalUrl)) {
            openMediaViewer({ url, name, kind: mediaKind });
            return;
          }
          void Linking.openURL(url).catch(() => {});
        }}
        className="flex items-center gap-1.5 bg-surface border border-line rounded-md px-2 py-1.5 text-xs min-h-10"
      >
        {label}
      </Button>
    );
  }
  return (
    <Div className="flex items-center gap-1.5 bg-surface border border-line rounded-md px-2 py-1.5 text-xs min-h-10">
      {label}
    </Div>
  );
}
