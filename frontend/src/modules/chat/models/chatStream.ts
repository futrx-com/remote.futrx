import type { ChatInteractionIntent } from "@/modules/chat/models/chatInteraction.ts";
import type { ChatEvent } from "@/modules/chat/models/chat.ts";

export interface ChatStream {
  readonly isOpen: boolean;
  sendPrompt(text: string, clientId?: string): boolean;
  cancel(): boolean;
  respondInteraction(
    interactionId: string,
    method: string,
    intent: ChatInteractionIntent,
  ): boolean;
  close(): void;
}

export interface ChatStreamCallbacks {
  onOpen: () => void;
  onEvent: (event: ChatEvent) => void;
  onClose: () => void;
}
