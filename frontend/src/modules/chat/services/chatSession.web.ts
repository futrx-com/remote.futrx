import type { ChatSession } from "@/modules/chat/models/chatSession";
import { chatService } from "@/modules/chat/services/chatService.web.ts";

export function createChatSession(_origin?: string): ChatSession {
  return chatService;
}
