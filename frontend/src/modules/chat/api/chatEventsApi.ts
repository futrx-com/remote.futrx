import { requestJson } from "@/core/api/apiRequest.ts";
import { openChatStream } from "@/modules/chat/api/chatStream.ts";
import type { ChatEventPage } from "@/modules/chat/models/chat.ts";
import type { ChatStream } from "@/modules/chat/ports/chatStream.ts";
import type { ChatStreamCallbacks } from "@/modules/chat/ports/chatStream.ts";
import { API_ROUTES } from "@/core/config/routes.ts";

export const chatEventsApi = {
  rewind: (id: string, beforeT: number) =>
    requestJson<ChatEventPage>("POST", API_ROUTES.chats.rewind(id), { beforeT }),

  openStream: (
    id: string,
    latestSeq: () => number,
    callbacks: ChatStreamCallbacks
  ): ChatStream => openChatStream(id, latestSeq, callbacks),
};
