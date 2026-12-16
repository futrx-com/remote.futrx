import { useEffect, useState } from "preact/hooks";
import { chatJumpRequestStore } from "@/core/state/memory/web/chatJumpRequestStore.web.ts";

/** The pending request to open `chatId` at a message, kept current. */
export function useChatJumpRequest(chatId: string) {
  const [request, setRequest] = useState(() =>
    chatJumpRequestStore.getState().peek(chatId),
  );
  useEffect(() => {
    setRequest(chatJumpRequestStore.getState().peek(chatId));
    return chatJumpRequestStore.subscribe(() =>
      setRequest(chatJumpRequestStore.getState().peek(chatId)),
    );
  }, [chatId]);
  return { request, take: chatJumpRequestStore.getState().take };
}
