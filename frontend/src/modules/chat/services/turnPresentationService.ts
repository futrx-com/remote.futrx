import type { AssistantMessagePart } from "@/modules/chat/models/chatMessage.ts";

export interface TurnLayout {
  /** Part indexes that make up the work log: planning, narration, tool calls. */
  work: number[];
  /** Part indexes that stay on screen below the log: the reply itself. */
  reply: number[];
}

// Decides what a turn folds away once it has finished, and how long it took.
class TurnPresentationService {
  /**
   * A finished turn keeps its closing text on screen and folds everything that
   * led there. Anything still waiting on the reader, and a turn failure, is
   * never folded: a collapsed row must not hide a question or an error.
   * A turn that did no work (plain text) has nothing to fold.
   */
  layout(parts: AssistantMessagePart[]): TurnLayout {
    let replyStart = parts.length;
    while (replyStart > 0) {
      const part = parts[replyStart - 1];
      if (part.kind !== "text" && part.kind !== "turn-status") break;
      replyStart--;
    }

    const work: number[] = [];
    const reply: number[] = [];
    parts.forEach((part, index) => {
      if (index >= replyStart || this.mustStayVisible(part)) reply.push(index);
      else work.push(index);
    });
    return { work, reply };
  }

  mustStayVisible(part: AssistantMessagePart): boolean {
    if (part.kind === "interaction")
      return part.status === "pending" || part.status === "unanswered";
    if (part.kind === "turn-status") return true;
    // The question card owns its own answered state, and an unanswered one is
    // the only way forward for the conversation.
    return part.kind === "tool" && part.name === "AskUserQuestion";
  }

  /** "7s", "11m 39s", "2h 5m". */
  duration(ms: number): string {
    const total = Math.max(0, Math.floor(ms / 1000));
    if (total < 60) return `${total}s`;
    const minutes = Math.floor(total / 60);
    if (minutes < 60) {
      const seconds = total % 60;
      return seconds ? `${minutes}m ${seconds}s` : `${minutes}m`;
    }
    const rest = minutes % 60;
    return rest
      ? `${Math.floor(minutes / 60)}h ${rest}m`
      : `${Math.floor(minutes / 60)}h`;
  }

  /** The header of a finished turn. Without both ends there is no honest
   *  duration, so the header says what happened instead of inventing one. */
  workedLabel(
    startedAt: number | undefined,
    endedAt: number | undefined,
    steps: number,
  ): string {
    if (startedAt && endedAt && endedAt - startedAt >= 1000) {
      return `Worked for ${this.duration(endedAt - startedAt)}`;
    }
    return `Worked through ${steps} ${steps === 1 ? "step" : "steps"}`;
  }
}

export const turnPresentationService = new TurnPresentationService();
