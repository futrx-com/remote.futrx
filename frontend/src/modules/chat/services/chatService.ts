import { chatApi } from "@/modules/chat/transport/chatApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const chatService = {
  create: chatApi.create.bind(chatApi),
  delete: chatApi.delete.bind(chatApi),
  fork: chatApi.fork.bind(chatApi),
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
