import { API_ROUTES, WEB_SOCKET_ROUTES } from "@/core/constants/routes";
import {
  request,
  subscribe,
} from "@/core/transport/http/mobile/remoteConnection";
import type {
  ChatEvent,
  ChatMeta,
  ChatEventPage,
} from "@/modules/chat/models/chat";
import type { ChatStreamCallbacks } from "@/modules/chat/models/chatStream";
import type { TranscriptPageQuery } from "@/modules/chat/models/chatSession";
import {
  transcriptPageToEventPage,
  transcriptQuery,
  type TranscriptPagePayload,
} from "@/modules/chat/transport/http/chatTranscriptPage";

export function createMobileChatSessionApi(origin: string) {
  return {
    fetch: (id: string) => request<ChatMeta>(origin, API_ROUTES.chats.item(id)),
    async fetchTranscript(id: string, query: TranscriptPageQuery = {}) {
      const page = await request<TranscriptPagePayload>(
        origin,
        API_ROUTES.chats.transcript(id, transcriptQuery(query)),
      );
      return transcriptPageToEventPage(page);
    },
    rewind: (id: string, beforeT: number) =>
      request<ChatEventPage>(origin, API_ROUTES.chats.rewind(id), "POST", {
        beforeT,
      }),
    openStream(
      id: string,
      latestSeq: () => number,
      callbacks: ChatStreamCallbacks,
    ) {
      let socket: WebSocket | null = null;
      const close = subscribe<ChatEvent>(
        origin,
        () => WEB_SOCKET_ROUTES.chat(id, latestSeq()),
        callbacks.onEvent,
        (connection) => {
          socket = connection;
          if (connection) callbacks.onOpen();
          else callbacks.onClose();
        },
      );
      function send(message: object): boolean {
        if (socket?.readyState !== WebSocket.OPEN) return false;
        socket.send(JSON.stringify(message));
        return true;
      }
      return {
        get isOpen() {
          return socket?.readyState === WebSocket.OPEN;
        },
        sendPrompt: (text: string, clientId?: string) =>
          send({ type: "prompt", text, clientId }),
        cancel: () => send({ type: "cancel" }),
        respondInteraction: (
          interactionId: string,
          response: { result?: unknown; error?: unknown },
        ) => send({ type: "interaction_response", interactionId, ...response }),
        close() {
          close();
          socket = null;
        },
      };
    },
  };
}
