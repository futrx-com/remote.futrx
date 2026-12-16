import type { ChatSession } from "@/modules/chat/models/chatSession";
import { createMobileChatSessionApi } from "@/modules/chat/transport/http/mobile/chatSessionApi";
import { chatInteractionService } from "@/modules/chat/services/chatInteractionService";

export function createChatSession(origin = ""): ChatSession {
  const api = createMobileChatSessionApi(origin);
  return {
    ...api,
    openStream(id, latestSeq, callbacks) {
      const stream = api.openStream(id, latestSeq, callbacks);
      return {
        get isOpen() {
          return stream.isOpen;
        },
        sendPrompt: stream.sendPrompt,
        cancel: stream.cancel,
        close: stream.close,
        respondInteraction: (interactionId, method, intent) =>
          stream.respondInteraction(
            interactionId,
            chatInteractionService.encodeResponse(method, intent),
          ),
      };
    },
  };
}
