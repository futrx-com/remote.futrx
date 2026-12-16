import { useEffect, useRef } from "preact/hooks";
import type { ChatStatus } from "@/modules/chat/models/chat.ts";
import { chatService } from "@/modules/chat/services/web/chatService.web.ts";
import { isPushPageFocused } from "@/modules/notifications/services/web/pushPageFocus.web.ts";

export function useChatReadMarker({
  chatId,
  eventCount,
  status,
}: {
  chatId: string;
  eventCount: number;
  status: ChatStatus;
}) {
  const readMarkerRef = useRef("");

  useEffect(() => {
    if (status !== "ready") return;
    const markWhenVisible = () => {
      if (!isPushPageFocused()) return;
      const key = `${chatId}:${eventCount}`;
      if (readMarkerRef.current === key) return;
      readMarkerRef.current = key;
      void chatService.markRead(chatId).catch(() => {
        // A failed request should be retried when the tab regains focus.
        if (readMarkerRef.current === key) readMarkerRef.current = "";
      });
    };
    markWhenVisible();
    window.addEventListener("focus", markWhenVisible);
    document.addEventListener("visibilitychange", markWhenVisible);
    return () => {
      window.removeEventListener("focus", markWhenVisible);
      document.removeEventListener("visibilitychange", markWhenVisible);
    };
  }, [chatId, eventCount, status]);
}
