import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useTurnVisibility } from "@/modules/chat/hooks/useTurnVisibility.ts";
import {
  INITIAL_VISIBLE_BLOCKS,
  LOAD_MORE_BLOCKS,
} from "@/modules/chat/constants/chat.ts";
import type { RefObject } from "preact";
import { useEffect, useMemo, useState } from "preact/hooks";
import { CHAT_BLOCK_TIME_ATTRIBUTE } from "@/modules/chat/constants/chat.ts";
import type {
  ChatStatus,
  HandoffCompaction,
} from "@/modules/chat/models/chat.ts";
import type {
  ChatMessageBlock,
  HydratedTextPart,
} from "@/modules/chat/models/chatMessage.ts";
import { MessageBlock } from "@/modules/chat/ui/messages/MessageBlock.tsx";
import { Loader, RotateCcw } from "@/core/ui/icons.tsx";
import { TurnActivity } from "@/modules/chat/ui/messages/TurnActivity.tsx";

import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";

export function MessageList({
  status,
  locallyStartedTurn,
  handoff,
  blocks,
  hydratedTextPart,
  hasOlder,
  loadingOlder,
  error,
  chatId,
  cwd,
  scrollRef,
  contentRef,
  bottomRef,
  onScroll,
  onAnswerQuestion,
  canResume,
  onRespondInteraction,
  onLoadOlder,
  onRewind,
  streamingPresentation,
  hasNewer = false,
  loadingNewer = false,
  onLoadNewer,
  revealT = null,
  expandWork = false,
  onToggleWork,
}: {
  status: ChatStatus;
  locallyStartedTurn: boolean;
  handoff: HandoffCompaction | null;
  blocks: ChatMessageBlock[];
  hydratedTextPart?: HydratedTextPart | null;
  hasOlder: boolean;
  loadingOlder: boolean;
  error: string | null;
  chatId: string;
  cwd?: string;
  scrollRef: RefObject<HTMLDivElement>;
  contentRef: RefObject<HTMLDivElement>;
  bottomRef: RefObject<HTMLDivElement>;
  onScroll: () => void;
  onAnswerQuestion: (text: string) => boolean;
  canResume: boolean;
  onRespondInteraction?: ChatInteractionResponder;
  onLoadOlder: () => Promise<void>;
  onRewind: (t: number, text: string) => void;
  streamingPresentation: "blocks" | "tokens";
  /** The blocks are a window of older messages; newer ones load on request. */
  hasNewer?: boolean;
  loadingNewer?: boolean;
  onLoadNewer?: () => Promise<void>;
  /** Keep the block containing this event time rendered, for find's jumps. */
  revealT?: number | null;
  /** Open every work log, so find-in-chat can search inside them. */
  expandWork?: boolean;
  onToggleWork?: () => void;
}) {
  const { plural } = useTextFormat();
  const { hasVisibleAssistantContent, showTurnActivity } = useTurnVisibility();

  const [visibleBlockCount, setVisibleBlockCount] = useState(
    INITIAL_VISIBLE_BLOCKS,
  );
  const firstVisibleIndex = Math.max(0, blocks.length - visibleBlockCount);
  const hiddenCount = firstVisibleIndex;
  const visibleBlocks = useMemo(
    () => blocks.slice(firstVisibleIndex),
    [blocks, firstVisibleIndex],
  );

  useEffect(() => {
    setVisibleBlockCount(INITIAL_VISIBLE_BLOCKS);
  }, [chatId]);

  // A block starts at its first event, so the one holding `revealT` is the
  // last that starts at or before it.
  useEffect(() => {
    if (revealT === null) return;
    let target = 0;
    blocks.forEach((block, index) => {
      if (block.t <= revealT) target = index;
    });
    setVisibleBlockCount((count) => Math.max(count, blocks.length - target));
  }, [revealT, blocks]);

  async function showOlder() {
    if (hiddenCount > 0) {
      setVisibleBlockCount((count) => count + LOAD_MORE_BLOCKS);
      return;
    }
    const element = scrollRef.current;
    const beforeHeight = element?.scrollHeight ?? 0;
    const beforeTop = element?.scrollTop ?? 0;
    await onLoadOlder();
    setVisibleBlockCount((count) => count + LOAD_MORE_BLOCKS);
    requestAnimationFrame(() => {
      const next = scrollRef.current;
      if (!next) return;
      next.scrollTop = beforeTop + next.scrollHeight - beforeHeight;
    });
  }

  // A turn's duration runs from the prompt it answers.
  const lastBlock = blocks.at(-1);
  const promptAt = (index: number): number | undefined => {
    const previous = blocks[index - 1];
    return previous?.type === "user" ? previous.t : undefined;
  };
  const liveTurnShown =
    lastBlock?.type === "assistant" &&
    !lastBlock.isComplete &&
    hasVisibleAssistantContent(lastBlock);

  return (
    <div
      ref={scrollRef}
      onScroll={onScroll}
      aria-busy={status === "loading"}
      class="codex-message-scroll h-full overflow-y-auto overflow-x-hidden touch-scroll scrollbar-thin px-4 pb-10 pt-5 sm:px-6 md:px-8 md:pt-8"
    >
      {/* Position the reading column so WebKit paints selection gaps inside it. */}
      <div
        ref={contentRef}
        class="relative mx-auto w-full min-w-0 max-w-[48rem] space-y-6 md:space-y-8"
      >
        {(hiddenCount > 0 || hasOlder) && (
          <div class="flex justify-center">
            <button
              type="button"
              onClick={showOlder}
              disabled={loadingOlder}
              aria-busy={loadingOlder}
              class="inline-flex h-8 max-md:h-11 items-center gap-2 rounded-control px-3 text-[12px] text-ink-400 transition-colors hover:bg-tint-strong hover:text-ink-100"
            >
              {loadingOlder && (
                <Loader
                  aria-hidden="true"
                  class="size-3.5 motion-safe:animate-spin"
                />
              )}
              {hiddenCount > 0
                ? `Show ${Math.min(hiddenCount, LOAD_MORE_BLOCKS)} older ${plural(Math.min(hiddenCount, LOAD_MORE_BLOCKS), "message")}`
                : loadingOlder
                  ? "Loading older messages"
                  : "Load older messages"}
            </button>
          </div>
        )}

        {visibleBlocks.map((block, index) => {
          const blockIndex = firstVisibleIndex + index;
          const holdsReveal =
            revealT !== null &&
            block.type === "assistant" &&
            revealT >= block.t &&
            revealT <= (block.endedAt ?? block.t);
          const showResume =
            !hasNewer &&
            status === "ready" &&
            block === lastBlock &&
            block.type === "assistant" &&
            block.parts.some(
              (part) =>
                part.kind === "turn-status" && part.status === "stopped",
            );
          return (
            <div
              key={`${block.type}-${block.t}-${blockIndex}`}
              {...{ [CHAT_BLOCK_TIME_ATTRIBUTE]: block.t }}
            >
              <MessageBlock
                block={block}
                startedAt={promptAt(blockIndex)}
                expandWork={expandWork || holdsReveal}
                onToggleWork={onToggleWork}
                hydratedPartIndex={
                  block.type === "assistant" &&
                  block.t === hydratedTextPart?.assistantT
                    ? hydratedTextPart.partIndex
                    : -1
                }
                streaming={
                  !hasNewer &&
                  status === "streaming" &&
                  blockIndex === blocks.length - 1
                }
                streamingPresentation={streamingPresentation}
                chatId={chatId}
                cwd={cwd}
                onAnswerQuestion={onAnswerQuestion}
                onRespondInteraction={onRespondInteraction}
                onRewind={onRewind}
              />
              {showResume && (
                <button
                  type="button"
                  disabled={!canResume}
                  onClick={() =>
                    onAnswerQuestion("Continue where you left off.")
                  }
                  class="mt-2 inline-flex min-h-9 items-center gap-2 rounded-full bg-tint px-3 text-sm text-ink-100 transition-colors hover:bg-tint-strong disabled:opacity-50 max-md:min-h-11"
                >
                  <RotateCcw aria-hidden="true" class="size-4" />
                  Resume
                </button>
              )}
            </div>
          );
        })}

        {hasNewer && (
          <div class="flex justify-center">
            <button
              type="button"
              onClick={() => void onLoadNewer?.()}
              disabled={loadingNewer}
              aria-busy={loadingNewer}
              class="inline-flex h-8 max-md:h-11 items-center gap-2 rounded-control px-3 text-[12px] text-ink-400 transition-colors hover:bg-tint-strong hover:text-ink-100"
            >
              {loadingNewer && (
                <Loader
                  aria-hidden="true"
                  class="size-3.5 motion-safe:animate-spin"
                />
              )}
              {loadingNewer ? "Loading newer messages" : "Load newer messages"}
            </button>
          </div>
        )}

        {/* A turn already on screen carries its own run card. */}
        {!hasNewer &&
          (!liveTurnShown || handoff) &&
          showTurnActivity(status, blocks, locallyStartedTurn, handoff) && (
            <TurnActivity
              handoff={handoff}
              startedAt={lastBlock?.type === "user" ? lastBlock.t : undefined}
            />
          )}

        {error &&
          !(lastBlock?.type === "error" && lastBlock.message === error) && (
            <div class="rounded-card border border-accent-red/25 bg-accent-red/[0.08] p-3 text-[13px] text-accent-red [overflow-wrap:anywhere]">
              {error}
            </div>
          )}

        <div ref={bottomRef} class="h-px" aria-hidden="true" />
      </div>
    </div>
  );
}
