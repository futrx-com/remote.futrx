import { useTurnVisibility } from "@/modules/chat/hooks/web/useTurnVisibility.web.ts";
import { useTurnPresentation } from "@/modules/chat/hooks/useTurnPresentation.ts";
import { useTurnInsights } from "@/modules/chat/hooks/useTurnInsights.ts";
import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";
import { useMemo, useState } from "preact/hooks";
import type { AssistantMessageBlock } from "@/modules/chat/models/chatMessage.ts";
import { AssistantPartList } from "@/modules/chat/ui/web/messages/AssistantPartList.web.tsx";
import { CopyButton } from "@/modules/chat/ui/web/messages/CopyButton.web.tsx";
import { FileChanges } from "@/modules/chat/ui/web/messages/FileChanges.web.tsx";
import {
  LiveRunCard,
  WorkedRunCard,
} from "@/modules/chat/ui/web/messages/RunCard.web.tsx";

export function AssistantMessage({
  block,
  hydratedPartIndex,
  streaming,
  startedAt,
  expandWork = false,
  onToggleWork,
  chatId,
  cwd,
  onAnswerQuestion,
  onRespondInteraction,
  streamingPresentation,
}: {
  block: AssistantMessageBlock;
  hydratedPartIndex?: number;
  streaming: boolean;
  /** When the prompt this turn answers was sent. */
  startedAt?: number;
  /** Find-in-chat needs the work log in the page to match inside it. */
  expandWork?: boolean;
  /** Called before a fold opens or closes, so the thread can hold its place. */
  onToggleWork?: () => void;
  chatId?: string;
  cwd?: string;
  onAnswerQuestion?: (text: string) => boolean;
  onRespondInteraction?: ChatInteractionResponder;
  streamingPresentation: "blocks" | "tokens";
}) {
  const { hasVisibleAssistantContent } = useTurnVisibility();
  const { turnPresentationService } = useTurnPresentation();
  const { turnInsightService } = useTurnInsights();
  const live = streaming && !block.isComplete;
  const layout = useMemo(
    () => turnPresentationService.layout(block.parts),
    [block.parts],
  );
  // Edits are diffed for their line counts, so only once the turn has settled.
  const files = useMemo(
    () => (live ? [] : turnInsightService.fileChanges(block.parts)),
    [live, block.parts],
  );
  const [workOpen, setWorkOpen] = useState(false);
  if (!hasVisibleAssistantContent(block)) return null;

  const open = workOpen || expandWork;
  const folded = new Set(layout.work);
  const hidden = open ? undefined : folded;
  const toggleWork = () => {
    onToggleWork?.();
    setWorkOpen((current) => !current);
  };
  const replyText = () =>
    layout.reply
      .map((index) => block.parts[index])
      .flatMap((part) => (part.kind === "text" ? [part.text] : []))
      .join("\n\n");
  const hasReplyText = layout.reply.some(
    (index) => block.parts[index].kind === "text",
  );

  return (
    <div class="codex-assistant-block group/turn min-w-0 max-w-full space-y-2">
      {live ? (
        <LiveRunCard
          startedAt={startedAt || block.t}
          activity={turnInsightService.activity(block.parts)}
          open={open}
          onToggle={layout.work.length > 0 ? toggleWork : undefined}
          steps={
            block.parts.filter(
              (part) => part.kind === "tool" || part.kind === "collaboration",
            ).length
          }
        />
      ) : layout.work.length > 0 ? (
        <WorkedRunCard
          endedAt={block.endedAt}
          tallies={turnInsightService.tallies(block.parts)}
          label={turnPresentationService.workedLabel(
            startedAt || block.t,
            block.endedAt,
            layout.work.length,
          )}
          open={open}
          onToggle={toggleWork}
        />
      ) : null}

      <AssistantPartList
        parts={block.parts}
        hidden={hidden}
        secondary={folded}
        hydratedPartIndex={hydratedPartIndex}
        streaming={live}
        streamingPresentation={streamingPresentation}
        chatId={chatId}
        cwd={cwd}
        onAnswerQuestion={onAnswerQuestion}
        onRespondInteraction={onRespondInteraction}
      />

      <FileChanges files={files} />

      {!live && hasReplyText && (
        <div
          data-find-skip
          class="-ml-1.5 flex items-center gap-1 md:opacity-0 md:transition-opacity md:group-hover/turn:opacity-100 md:group-focus-within/turn:opacity-100"
        >
          <CopyButton text={replyText} label="Copy reply" />
        </div>
      )}
    </div>
  );
}
