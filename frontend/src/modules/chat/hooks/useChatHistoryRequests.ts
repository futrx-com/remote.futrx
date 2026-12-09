import { chatService } from "@/modules/chat/services/chatService.ts";

/** The git-history requests the history drawer makes for a chat's workspace. */
export function useChatHistoryRequests() {
  return {
    fetchHistoryRepos: chatService.fetchHistoryRepos,
    fetchHistoryCommits: chatService.fetchHistoryCommits,
    fetchHistoryDiff: chatService.fetchHistoryDiff,
    historyCheckout: chatService.historyCheckout,
  };
}
