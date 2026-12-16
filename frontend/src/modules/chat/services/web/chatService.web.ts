import { chatApi } from "@/modules/chat/transport/http/web/chatApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const chatService = {
  fetch: chatApi.fetch.bind(chatApi),
  fetchTranscript: chatApi.fetchTranscript.bind(chatApi),
  markRead: chatApi.markRead.bind(chatApi),
  markUnread: chatApi.markUnread.bind(chatApi),
  openStream: chatApi.openStream.bind(chatApi),
  rewind: chatApi.rewind.bind(chatApi),
  searchChats: chatApi.searchChats.bind(chatApi),
  searchTranscript: chatApi.searchTranscript.bind(chatApi),
  update: chatApi.update.bind(chatApi),
};
