import type { ChatEventPage, ChatMeta } from "./chat";
import type { ChatStream, ChatStreamCallbacks } from "./chatStream";

export interface TranscriptPageQuery {
  limit?: number;
  before?: number;
  anchor?: number;
  newer?: number;
}

export interface ChatSession {
  fetch(id: string): Promise<ChatMeta>;
  fetchTranscript(
    id: string,
    query?: TranscriptPageQuery,
  ): Promise<ChatEventPage>;
  openStream(
    id: string,
    latestSeq: () => number,
    callbacks: ChatStreamCallbacks,
  ): ChatStream;
  rewind(id: string, before: number): Promise<ChatEventPage>;
}
