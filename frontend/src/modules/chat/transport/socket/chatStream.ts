import { ReconnectingJsonWebSocket } from "@/core/transport/socket/reconnectingJsonSocket.ts";
import { webSocketUrl } from "@/core/transport/socket/webSocketUrl.ts";
import type { ChatEvent } from "@/modules/chat/models/chat.ts";
import type { ChatStream } from "@/modules/chat/models/chatStream.ts";
import type { ChatStreamCallbacks } from "@/modules/chat/models/chatStream.ts";
import { WEB_SOCKET_ROUTES } from "@/core/constants/routes.ts";
import { CHAT_STREAM_MESSAGE_TYPES } from "@/core/constants/api.ts";
import type { ChatInteractionIntent } from "@/modules/chat/models/chatInteraction.ts";
import { chatInteractionService } from "@/modules/chat/services/chatInteractionService.ts";
import { promptTimeZone } from "@/modules/chat/services/promptTimeZone.ts";

export function openChatStream(
  chatId: string,
  latestSeq: () => number,
  callbacks: ChatStreamCallbacks,
): ChatStream {
  const stream = new ReconnectingChatStream(chatId, latestSeq, callbacks);
  stream.open();
  return stream;
}

class ReconnectingChatStream implements ChatStream {
  readonly #connection: ReconnectingJsonWebSocket<ChatEvent>;

  constructor(
    chatId: string,
    latestSeq: () => number,
    callbacks: ChatStreamCallbacks,
  ) {
    this.#connection = new ReconnectingJsonWebSocket({
      resolveUrl: () =>
        webSocketUrl(WEB_SOCKET_ROUTES.chat(chatId, latestSeq())),
      onOpen: callbacks.onOpen,
      onMessage: callbacks.onEvent,
      onClose: callbacks.onClose,
    });
  }

  get isOpen(): boolean {
    return this.#connection.isOpen;
  }

  open(): void {
    this.#connection.start();
  }

  sendPrompt(text: string, clientId?: string): boolean {
    return this.#connection.send({
      type: CHAT_STREAM_MESSAGE_TYPES.prompt,
      text,
      clientId,
      // Read at send time: a browser can follow the operating system's zone
      // across a session, and every prompt carries the zone it was sent in.
      timeZone: promptTimeZone(),
    });
  }

  cancel(): boolean {
    return this.#connection.send({ type: CHAT_STREAM_MESSAGE_TYPES.cancel });
  }

  respondInteraction(
    interactionId: string,
    method: string,
    intent: ChatInteractionIntent,
  ): boolean {
    const response = chatInteractionService.encodeResponse(method, intent);
    return this.#connection.send({
      type: CHAT_STREAM_MESSAGE_TYPES.interactionResponse,
      interactionId,
      ...response,
    });
  }

  close(): void {
    this.#connection.stop();
  }
}
