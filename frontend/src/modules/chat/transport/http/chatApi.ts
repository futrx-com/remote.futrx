import { requestJson } from "@/core/transport/http/apiRequest.ts";
import { chatEventsApi } from "@/modules/chat/transport/http/chatEventsApi.ts";
import { chatHistoryApi } from "@/modules/chat/transport/http/chatHistoryApi.ts";
import {
  fetchFullTranscriptContent,
  fetchTranscript,
  fetchTranscriptContent,
  searchTranscript,
  searchChats,
} from "@/modules/chat/transport/http/chatTranscriptApi.ts";
import type {
  ChatMeta,
  CreateChatInput,
  UpdateChatInput,
} from "@/modules/chat/models/chat.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const chatApi = {
  list: () => requestJson<ChatMeta[]>("GET", API_ROUTES.chats.collection),
  create: (body: CreateChatInput = {}) =>
    requestJson<ChatMeta>("POST", API_ROUTES.chats.collection, body),
  fetch: (id: string) =>
    requestJson<ChatMeta>("GET", API_ROUTES.chats.item(id)),
  update: (id: string, body: UpdateChatInput) =>
    requestJson<ChatMeta>("PATCH", API_ROUTES.chats.item(id), body),
  markRead: (id: string) =>
    requestJson<ChatMeta>("POST", API_ROUTES.chats.read(id), {}),
  markUnread: (id: string) =>
    requestJson<ChatMeta>("POST", API_ROUTES.chats.unread(id), {}),
  delete: (id: string) =>
    requestJson<{ ok: boolean }>("DELETE", API_ROUTES.chats.item(id)),
  fork: (id: string) =>
    requestJson<ChatMeta>("POST", API_ROUTES.chats.fork(id), {}),
  fetchTranscript,
  searchTranscript,
  searchChats,
  fetchTranscriptContent,
  fetchFullTranscriptContent,
  rewind: chatEventsApi.rewind,
  ...chatHistoryApi,
  openStream: chatEventsApi.openStream,
};
