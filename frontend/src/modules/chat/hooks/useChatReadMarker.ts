import { useEffect, useRef } from "react";
import type { ChatStatus } from "@/modules/chat/models/chat.ts";
import { chatService } from "@/modules/chat/services/chatService.ts";
import { appLifecycleService } from "@/core/services/appLifecycleService";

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
      if (!appLifecycleService.isFocused()) return;
      const key = `${chatId}:${eventCount}`;
      if (readMarkerRef.current === key) return;
      readMarkerRef.current = key;
      void chatService.markRead(chatId).catch(() => {
        // A failed request should be retried when the tab regains focus.
        if (readMarkerRef.current === key) readMarkerRef.current = "";
      });
    };
    markWhenVisible();
    return appLifecycleService.subscribe(markWhenVisible);
  }, [chatId, eventCount, status]);
}
