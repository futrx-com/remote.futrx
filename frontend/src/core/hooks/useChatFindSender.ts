import { chatFindSenderService } from "@/core/services/chatFindSenderService.ts";
export type { ChatFindSenderRole } from "@/core/services/chatFindSenderService.ts";

const chatFindSender = { chatFindSenderService };

export function useChatFindSender() {
  return chatFindSender;
}
