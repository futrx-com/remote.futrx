import { useTurnVisibility } from "@/modules/chat/hooks/useTurnVisibility.ts";
import { useTurnPresentation } from "@/modules/chat/hooks/useTurnPresentation.ts";
import { useTurnInsights } from "@/modules/chat/hooks/useTurnInsights.ts";
import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";
import { useEffect, useMemo, useState } from "preact/hooks";
import type { AssistantMessageBlock } from "@/modules/chat/models/chatMessage.ts";
import { AssistantPartList } from "@/modules/chat/ui/messages/AssistantPartList.tsx";
import { CopyButton } from "@/modules/chat/ui/messages/CopyButton.tsx";
import { FileChanges } from "@/modules/chat/ui/messages/FileChanges.tsx";
import {
  LiveRunCard,
  WorkedRunCard,
} from "@/modules/chat/ui/messages/RunCard.tsx";

/** How many of a running turn's latest steps stay on screen. */
const LIVE_STEPS = 6;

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
  const [earlierOpen, setEarlierOpen] = useState(false);
  useEffect(() => {
    if (!live) setEarlierOpen(false);
  }, [live]);

  if (!hasVisibleAssistantContent(block)) return null;

  const open = workOpen || expandWork;
  const folded = new Set(layout.work);

  // While running, older steps tuck behind a count so the latest one stays in
  // view. Anything that needs the reader is exempt.
  const earlier = live
    ? block.parts
        .map((_, index) => index)
        .slice(0, -LIVE_STEPS)
        .filter(
          (index) =>
            !turnPresentationService.mustStayVisible(block.parts[index]),
        )
    : [];
  const hidden = new Set(
    live ? (earlierOpen || expandWork ? [] : earlier) : open ? [] : layout.work,
  );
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
          steps={
            block.parts.filter(
              (part) => part.kind === "tool" || part.kind === "collaboration",
            ).length
          }
        />
      ) : layout.work.length > 0 ? (
        <WorkedRunCard
          tallies={turnInsightService.tallies(block.parts)}
          label={turnPresentationService.workedLabel(
            startedAt || block.t,
            block.endedAt,
            layout.work.length,
          )}
          open={open}
          onToggle={() => {
            onToggleWork?.();
            setWorkOpen(!open);
          }}
        />
      ) : null}

      {live && earlier.length > 0 && (
        <div class="run-step" data-node="dot">
          <button
            type="button"
            class="turn-step -mx-1.5 rounded-lg px-1.5 hover:text-ink-100"
            aria-expanded={earlierOpen}
            onClick={() => {
              onToggleWork?.();
              setEarlierOpen((current) => !current);
            }}
          >
            {earlierOpen ? "Hide" : "Show"} {earlier.length} earlier{" "}
            {earlier.length === 1 ? "step" : "steps"}
          </button>
        </div>
      )}

      <AssistantPartList
        parts={block.parts}
        hidden={hidden}
        secondary={live ? undefined : folded}
        timeline={live}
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
