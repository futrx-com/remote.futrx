import { useEffect, useState } from "react";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { WorkspaceView } from "@/core/models/routes.ts";
import {
  browserTitleForWorkspace,
  unreadChatCount,
  BASE_TITLE,
} from "@/modules/workspace/services/browserTitleService.ts";
import { desktopService } from "@/core/services/desktopService.ts";
import { appLifecycleService } from "@/core/state/memory/appLifecycle.web.ts";

export function useWorkspaceTitle({
  chats,
  activeChatId,
  view,
  enabled,
  loaded,
}: {
  chats: ChatMeta[];
  activeChatId: string | null;
  view: WorkspaceView;
  enabled: boolean;
  loaded: boolean;
}): void {
  const [focused, setFocused] = useState(appLifecycleService.isFocused);

  useEffect(() => {
    const refreshFocus = () => setFocused(appLifecycleService.isFocused());
    window.addEventListener("focus", refreshFocus);
    window.addEventListener("blur", refreshFocus);
    document.addEventListener("visibilitychange", refreshFocus);
    return () => {
      window.removeEventListener("focus", refreshFocus);
      window.removeEventListener("blur", refreshFocus);
      document.removeEventListener("visibilitychange", refreshFocus);
    };
  }, []);

  useEffect(() => {
    if (!enabled || !loaded) return;
    document.title = browserTitleForWorkspace(
      chats,
      activeChatId,
      view,
      focused,
    );
    desktopService.setBadge(
      unreadChatCount(chats, activeChatId, view, focused),
    );
  }, [chats, activeChatId, view, focused, enabled, loaded]);

  useEffect(
    () => () => {
      document.title = BASE_TITLE;
      desktopService.setBadge(0);
    },
    [],
  );
}
