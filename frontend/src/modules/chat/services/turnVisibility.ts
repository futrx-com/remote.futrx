import type {
  ChatStatus,
  HandoffCompaction,
} from "@/modules/chat/models/chat.ts";
import type {
  AssistantMessageBlock,
  ChatMessageBlock,
} from "@/modules/chat/models/chatMessage.ts";

export function showTerminalTurnStatus(status: string): boolean {
  return status === "failed" || status === "stopped";
}

export function hasVisibleAssistantContent(
  block: AssistantMessageBlock,
): boolean {
  return block.parts.some(
    (part) =>
      part.kind !== "turn-status" || showTerminalTurnStatus(part.status),
  );
}

export function showTurnActivity(
  status: ChatStatus,
  blocks: ChatMessageBlock[],
  locallyStartedTurn: boolean,
  handoff: HandoffCompaction | null = null,
): boolean {
  if (status !== "streaming") return false;
  if (handoff || locallyStartedTurn) return true;
  const last = blocks.at(-1);
  if (!last || last.type === "user") return true;
  if (last.type !== "assistant" || last.isComplete) return false;
  return last.parts.at(-1)?.kind !== "thinking";
}
