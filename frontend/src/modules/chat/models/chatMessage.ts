import type { ChatProvider } from "@/modules/chat/models/chat.ts";

export type AssistantMessagePart =
  | { kind: "text"; text: string }
  | {
      kind: "tool";
      id: string;
      name: string;
      input: Record<string, unknown>;
      output?: string;
      outputRef?: string;
      outputBytes?: number;
      outputTruncated?: boolean;
      isError?: boolean;
      status: "running" | "done";
    }
  | { kind: "thinking"; text: string }
  | {
      kind: "interaction";
      id: string;
      method: string;
      input: Record<string, unknown>;
      interactionKind: string;
      supportsCancellation: boolean;
      /** "pending", the outcome the provider reported, or "unanswered" when the
       *  turn ended first. */
      status: string;
      /** What the user answered, per question id; secret answers are never recorded. */
      answers?: Record<string, string[]>;
    }
  | {
      kind: "collaboration";
      id: string;
      name?: string;
      data: Record<string, unknown>;
      status: string;
    }
  | {
      kind: "turn-status";
      status: string;
      data?: Record<string, unknown>;
      provider?: ChatProvider;
    };

export type AssistantMessageBlock = {
  type: "assistant";
  parts: AssistantMessagePart[];
  t: number;
  /** Time of the latest event folded into this turn. */
  endedAt?: number;
  isComplete: boolean;
};

export type ChatMessageBlock =
  | { type: "user"; text: string; t: number; userEmail?: string }
  | AssistantMessageBlock
  | { type: "error"; message: string; t: number };

// Identifies the text part already present when an active chat is opened.
export type HydratedTextPart = { assistantT: number; partIndex: number };
