import type { UpdateChatInput } from "@/modules/chat/models/chat.ts";
import { chatApi } from "@/modules/chat/transport/http/chatApi.ts";

export function useChatMetaActions({
  chatId,
  refreshMeta,
}: {
  chatId: string;
  refreshMeta: () => Promise<void>;
}) {
  async function applyMeta(patch: UpdateChatInput) {
    try {
      await chatApi.update(chatId, patch);
      await refreshMeta();
    } catch (error) {
      alert("update failed: " + (error as Error).message);
    }
  }

  return { applyMeta };
}
