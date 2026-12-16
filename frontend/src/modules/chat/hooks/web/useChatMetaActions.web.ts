import type { UpdateChatInput } from "@/modules/chat/models/chat.ts";
import { chatService } from "@/modules/chat/services/web/chatService.web.ts";

export function useChatMetaActions({
  chatId,
  refreshMeta,
}: {
  chatId: string;
  refreshMeta: () => Promise<void>;
}) {
  async function applyMeta(patch: UpdateChatInput) {
    try {
      await chatService.update(chatId, patch);
      await refreshMeta();
    } catch (error) {
      alert("update failed: " + (error as Error).message);
    }
  }

  return { applyMeta };
}
