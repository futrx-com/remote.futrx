import { useTurnVisibility } from "@/modules/chat/hooks/useTurnVisibility.ts";
import { providerDisplayLabel } from "@/modules/chat/constants/chat.ts";
import type { AssistantMessagePart } from "@/modules/chat/models/chatMessage.ts";
import { ToolCall } from "@/modules/chat/ui/web/tool-calls/ToolCall.web.tsx";
import { StreamingText } from "@/modules/chat/ui/web/messages/StreamingText.web.tsx";
import { ThinkingBlock } from "@/modules/chat/ui/web/messages/ThinkingBlock.web.tsx";
import { InteractionCard } from "@/modules/chat/ui/web/interactions/InteractionCard.web.tsx";
import { CollaborationCard } from "@/modules/chat/ui/web/messages/CollaborationCard.web.tsx";
import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";

interface PartContext {
  streaming: boolean;
  hydratedPartIndex?: number;
  chatId?: string;
  cwd?: string;
  onAnswerQuestion?: (text: string) => boolean;
  onRespondInteraction?: ChatInteractionResponder;
  streamingPresentation: "blocks" | "tokens";
}

export function AssistantPartList({
  parts,
  hidden,
  secondary,
  timeline = false,
  ...context
}: PartContext & {
  parts: AssistantMessagePart[];
  /** Indexes folded away right now. */
  hidden?: ReadonlySet<number>;
  /** Indexes that belong to the work log and read as secondary. */
  secondary?: ReadonlySet<number>;
  /** The turn is running, so every part hangs on the timeline rail. */
  timeline?: boolean;
}) {
  const { showTerminalTurnStatus } = useTurnVisibility();
  // Every part keeps the same wrapper and key whether the turn is running,
  // finished, folded or open, so folding never remounts the reply (which would
  // replay its streaming reveal).
  return (
    <>
      {parts.map((part, index) => {
        if (hidden?.has(index)) return null;
        const content = renderPart(
          part,
          index,
          parts.length,
          context,
          showTerminalTurnStatus,
        );
        if (content === null) return null;
        return (
          <div
            key={`part-${index}`}
            className={`min-w-0 ${secondary?.has(index) ? "turn-work turn-enter run-step" : timeline ? "run-step" : ""}`}
            data-node={
              (part.kind === "tool" && part.name !== "AskUserQuestion") ||
              part.kind === "thinking"
                ? "icon"
                : "dot"
            }
          >
            {content}
          </div>
        );
      })}
    </>
  );
}

function renderPart(
  part: AssistantMessagePart,
  index: number,
  count: number,
  context: PartContext,
  showTerminalTurnStatus: (status: string) => boolean,
) {
  if (part.kind === "text") {
    return (
      <div className="codex-prose min-w-0 max-w-full text-[15px] leading-[1.72] text-ink-100 [overflow-wrap:anywhere]">
        <StreamingText
          text={part.text}
          hydrated={index === context.hydratedPartIndex}
          streaming={context.streaming && index === count - 1}
          presentation={context.streamingPresentation}
          chatId={context.chatId}
          cwd={context.cwd}
        />
      </div>
    );
  }

  if (part.kind === "thinking") {
    return (
      <ThinkingBlock
        text={part.text}
        active={context.streaming && index === count - 1}
      />
    );
  }

  if (part.kind === "interaction") {
    return (
      <InteractionCard
        key={part.id}
        part={part}
        onRespond={context.onRespondInteraction}
      />
    );
  }

  if (part.kind === "collaboration") {
    return (
      <CollaborationCard
        key={part.id}
        part={part}
        chatId={context.chatId}
        cwd={context.cwd}
      />
    );
  }

  if (part.kind === "turn-status") {
    // The turn header represents a running turn. Only failures need a
    // persistent transcript status line. An interruption ends the activity
    // indicator without adding another message row.
    if (!showTerminalTurnStatus(part.status)) return null;
    const providerLabel = part.provider
      ? providerDisplayLabel(part.provider)
      : "Agent";
    return (
      <div className="my-2 flex items-center gap-2 text-[12px] text-accent-red">
        <span
          className="h-1.5 w-1.5 rounded-full bg-accent-red"
          aria-hidden="true"
        />
        {providerLabel} turn: {part.status}
      </div>
    );
  }

  return (
    <ToolCall
      key={part.id}
      toolUseId={part.id}
      chatId={context.chatId}
      name={part.name}
      input={part.input}
      output={part.output}
      outputRef={part.outputRef}
      outputBytes={part.outputBytes}
      outputTruncated={part.outputTruncated}
      isError={part.isError}
      status={part.status}
      onAnswerQuestion={context.onAnswerQuestion}
    />
  );
}
