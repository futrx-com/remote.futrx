import { requestJson } from "@/api/apiRequest.ts";
import { openChatStream } from "@/api/chat/chatStream.ts";
import type { ChatEventPage } from "@/models/chat.ts";
import type { ChatStream, ChatStreamCallbacks } from "@/types/chatApi.ts";
import { API_ROUTES } from "@/config/routes.ts";

export const chatEventsApi = {
  rewind: (id: string, beforeT: number) =>
    requestJson<ChatEventPage>("POST", API_ROUTES.chats.rewind(id), { beforeT }),

  openStream: (
    id: string,
    latestSeq: () => number,
    callbacks: ChatStreamCallbacks
  ): ChatStream => openChatStream(id, latestSeq, callbacks),
};
