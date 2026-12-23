import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useTurnVisibility } from "@/modules/chat/hooks/useTurnVisibility.ts";
import {
  INITIAL_VISIBLE_BLOCKS,
  LOAD_MORE_BLOCKS,
} from "@/modules/chat/constants/chat.ts";
import { type RefObject } from "react";
import {
  ScrollView,
  type NativeScrollEvent,
  type NativeSyntheticEvent,
  type View,
} from "react-native";
import { useEffect, useMemo, useState } from "react";
import { CHAT_BLOCK_TIME_ATTRIBUTE } from "@/modules/chat/constants/chat.ts";
import type {
  ChatStatus,
  HandoffCompaction,
} from "@/modules/chat/models/chat.ts";
import type {
  ChatMessageBlock,
  HydratedTextPart,
} from "@/modules/chat/models/chatMessage.ts";
import { MessageBlock } from "@/modules/chat/ui/mobile/messages/MessageBlock.tsx";
import { Loader } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { TurnActivity } from "@/modules/chat/ui/mobile/messages/TurnActivity.tsx";

import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";
import { Button, Div } from "@/core/ui/mobile/Dom";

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
  onContentSizeChange,
  onScrollBeginDrag,
  onAnswerQuestion,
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
  scrollRef: RefObject<ScrollView | null>;
  contentRef: RefObject<View | null>;
  bottomRef: RefObject<View | null>;
  onScroll: (event: NativeSyntheticEvent<NativeScrollEvent>) => void;
  onContentSizeChange?: () => void;
  onScrollBeginDrag?: () => void;
  onAnswerQuestion: (text: string) => boolean;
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
    // The scroll view holds the reader's place while older blocks insert above.
    await onLoadOlder();
    setVisibleBlockCount((count) => count + LOAD_MORE_BLOCKS);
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
    <ScrollView
      ref={scrollRef}
      onScroll={onScroll}
      scrollEventThrottle={16}
      onContentSizeChange={onContentSizeChange}
      onScrollBeginDrag={onScrollBeginDrag}
      className="h-full"
      contentContainerClassName="px-4 pb-10 pt-5"
    >
      {/* Position the reading column so WebKit paints selection gaps inside it. */}
      <Div
        ref={contentRef}
        className="relative mx-auto w-full min-w-0 max-w-[48rem] space-y-6"
      >
        {(hiddenCount > 0 || hasOlder) && (
          <Div className="flex justify-center">
            <Button
              onClick={showOlder}
              disabled={loadingOlder}
              className="inline-flex h-8 items-center gap-2 rounded-control px-3 text-[12px] text-ink-400"
            >
              {loadingOlder && (
                <Div className="animate-spin">
                  <IcoOf as={Loader} className="size-3.5" />
                </Div>
              )}
              {hiddenCount > 0
                ? `Show ${Math.min(hiddenCount, LOAD_MORE_BLOCKS)} older ${plural(Math.min(hiddenCount, LOAD_MORE_BLOCKS), "message")}`
                : loadingOlder
                  ? "Loading older messages"
                  : "Load older messages"}
            </Button>
          </Div>
        )}

        {visibleBlocks.map((block, index) => {
          const blockIndex = firstVisibleIndex + index;
          const holdsReveal =
            revealT !== null &&
            block.type === "assistant" &&
            revealT >= block.t &&
            revealT <= (block.endedAt ?? block.t);
          return (
            <Div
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
            </Div>
          );
        })}

        {hasNewer && (
          <Div className="flex justify-center">
            <Button
              onClick={() => void onLoadNewer?.()}
              disabled={loadingNewer}
              className="inline-flex h-8 items-center gap-2 rounded-control px-3 text-[12px] text-ink-400"
            >
              {loadingNewer && (
                <Div className="animate-spin">
                  <IcoOf as={Loader} className="size-3.5" />
                </Div>
              )}
              {loadingNewer ? "Loading newer messages" : "Load newer messages"}
            </Button>
          </Div>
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
            <Div className="rounded-card border border-accent-red/25 bg-accent-red/[0.08] p-3 text-[13px] text-accent-red">
              {error}
            </Div>
          )}

        <Div ref={bottomRef} className="h-px" />
      </Div>
    </ScrollView>
  );
}
