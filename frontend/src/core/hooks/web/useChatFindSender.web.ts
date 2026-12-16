import { chatFindSenderService } from "@/core/services/web/chatFindSenderService.web.ts";
export type { ChatFindSenderRole } from "@/core/services/web/chatFindSenderService.web.ts";

const chatFindSender = { chatFindSenderService };

export function useChatFindSender() {
  return chatFindSender;
}
