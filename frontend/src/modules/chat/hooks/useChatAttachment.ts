import { chatAttachmentService } from "@/modules/chat/services/chatAttachmentService.ts";

const chatAttachment = { chatAttachmentService };

export function useChatAttachment() {
  return chatAttachment;
}
