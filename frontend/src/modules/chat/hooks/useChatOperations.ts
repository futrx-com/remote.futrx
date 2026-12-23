import { chatService } from "@/modules/chat/services/chatService.ts";
import { createChatInput } from "@/modules/chat/services/createChatInput.ts";
import { chatAttachmentService } from "@/modules/chat/services/chatAttachmentService.ts";

const operations = {
  create: chatService.create,
  update: chatService.update,
  delete: chatService.delete,
  fork: chatService.fork,
  markRead: chatService.markRead,
  markUnread: chatService.markUnread,
  createInput: createChatInput,
  attachments: chatAttachmentService,
};

export function useChatOperations() {
  return operations;
}
