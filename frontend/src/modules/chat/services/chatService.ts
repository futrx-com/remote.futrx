import { chatApi } from "@/modules/chat/transport/http/chatApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const chatService = {
  fetch: chatApi.fetch.bind(chatApi),
  fetchHistoryCommits: chatApi.fetchHistoryCommits.bind(chatApi),
  fetchHistoryDiff: chatApi.fetchHistoryDiff.bind(chatApi),
  fetchHistoryRepos: chatApi.fetchHistoryRepos.bind(chatApi),
  historyCheckout: chatApi.historyCheckout.bind(chatApi),
  fetchTranscript: chatApi.fetchTranscript.bind(chatApi),
  markRead: chatApi.markRead.bind(chatApi),
  markUnread: chatApi.markUnread.bind(chatApi),
  openStream: chatApi.openStream.bind(chatApi),
  rewind: chatApi.rewind.bind(chatApi),
  searchChats: chatApi.searchChats.bind(chatApi),
  searchTranscript: chatApi.searchTranscript.bind(chatApi),
  update: chatApi.update.bind(chatApi),
};
