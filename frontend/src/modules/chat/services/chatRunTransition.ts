import type { ChatStatus } from "@/modules/chat/models/chat.ts";

/** What a run transition is judged from: the chat on screen and its status. */
export interface ChatRunSnapshot {
  chatId: string;
  status: ChatStatus;
}

/**
 * Whether an agent run in the same chat just stopped streaming. A switch to
 * another chat is never a finished run, even when the chat left behind was
 * still streaming: that run is not over, it is just no longer on screen.
 */
export function chatRunFinished(
  previous: ChatRunSnapshot | null,
  next: ChatRunSnapshot,
): boolean {
  return (
    previous !== null &&
    previous.chatId === next.chatId &&
    previous.status === "streaming" &&
    next.status === "ready"
  );
}
