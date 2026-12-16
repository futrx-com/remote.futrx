import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import { openChatStream } from "@/modules/chat/transport/socket/web/chatStream.web.ts";
import type { ChatEventPage } from "@/modules/chat/models/chat.ts";
import type { ChatStream } from "@/modules/chat/models/chatStream.ts";
import type { ChatStreamCallbacks } from "@/modules/chat/models/chatStream.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const chatEventsApi = {
  rewind: (id: string, beforeT: number) =>
    requestJson<ChatEventPage>("POST", API_ROUTES.chats.rewind(id), {
      beforeT,
    }),

  openStream: (
    id: string,
    latestSeq: () => number,
    callbacks: ChatStreamCallbacks,
  ): ChatStream => openChatStream(id, latestSeq, callbacks),
};
