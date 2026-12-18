import { ComposerSkeleton } from "@/modules/chat/ui/web/composer/ComposerSkeleton.web.tsx";
import { MessageSkeleton } from "@/modules/chat/ui/web/messages/MessageSkeleton.web.tsx";
import type { HandoffCompaction } from "@/modules/chat/models/chat.ts";
import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";
import { type ReactNode, type RefObject } from "react";
import { useMemo } from "react";
import { THREAD_STARTER_SETS } from "@/modules/chat/constants/chat.ts";
import type { ChatMeta, ChatStatus } from "@/modules/chat/models/chat.ts";
import type {
  ChatMessageBlock,
  HydratedTextPart,
} from "@/modules/chat/models/chatMessage.ts";
import type { ChatFind } from "@/modules/chat/hooks/useChatFind.web.ts";
import {
  ChatComposer,
  type ChatComposerProps,
} from "@/modules/chat/ui/web/composer/ChatComposer.web.tsx";
import { ChatFindBar } from "@/modules/chat/ui/web/find/ChatFindBar.web.tsx";
import { JumpToLatestButton } from "@/modules/chat/ui/web/messages/JumpToLatestButton.web.tsx";
import { MessageList } from "@/modules/chat/ui/web/messages/MessageList.web.tsx";
import { ThreadHeader } from "@/modules/chat/ui/web/header/ThreadHeader.web.tsx";
import { ThreadEmptyState } from "@/modules/chat/ui/web/messages/ThreadEmptyState.web.tsx";
import { StarterPrompts } from "@/modules/chat/ui/web/messages/StarterPrompts.web.tsx";
import type { ProjectStatus } from "@/modules/projects/models/project.ts";

export function ChatThread({
  chat,
  find,
  blocks,
  hydratedTextPart,
  hasOlder,
  loadingOlder,
  status,
  locallyStartedTurn,
  handoff,
  error,
  composer,
  showJump,
  scrollRef,
  contentRef,
  bottomRef,
  onHamburger,
  onScroll,
  onJumpToBottom,
  onAnswerQuestion,
  onRespondInteraction,
  onLoadOlder,
  hasNewer,
  loadingNewer,
  onLoadNewer,
  revealT,
  onRewind,
  actions,
  projectName,
  projectStatus,
  streamingPresentation,
  onToggleWork,
  onPickStarter,
}: {
  chat: ChatMeta;
  find: ChatFind;
  blocks: ChatMessageBlock[];
  hydratedTextPart?: HydratedTextPart | null;
  hasOlder: boolean;
  loadingOlder: boolean;
  status: ChatStatus;
  locallyStartedTurn: boolean;
  handoff: HandoffCompaction | null;
  error: string | null;
  composer: ChatComposerProps;
  showJump: boolean;
  scrollRef: RefObject<HTMLDivElement | null>;
  contentRef: RefObject<HTMLDivElement | null>;
  bottomRef: RefObject<HTMLDivElement | null>;
  onHamburger: () => void;
  onScroll: () => void;
  onJumpToBottom: () => void;
  onAnswerQuestion: (text: string) => boolean;
  onRespondInteraction?: ChatInteractionResponder;
  onLoadOlder: () => Promise<void>;
  /** A window of older messages is shown, with newer ones not loaded. */
  hasNewer: boolean;
  loadingNewer: boolean;
  onLoadNewer: () => Promise<void>;
  /** Event time whose message must stay rendered, for find's jumps. */
  revealT: number | null;
  onRewind: (t: number, text: string) => void;
  /** Workspace controls. Rendered in the header on desktop and in the toolbar
   *  strip below it on mobile — only ever one of the two is visible. */
  actions: ReactNode;
  projectName?: string;
  projectStatus?: ProjectStatus;
  streamingPresentation: "blocks" | "tokens";
  /** Holds the thread's scroll position while a work log opens or closes. */
  onToggleWork: () => void;
  onPickStarter: (prompt: string) => void;
}) {
  const empty =
    status === "ready" &&
    blocks.length === 0 &&
    !hasOlder &&
    !hasNewer &&
    !error;

  const starters = useMemo(() => {
    const sets = THREAD_STARTER_SETS;
    return sets[Math.floor(Math.random() * sets.length)];
  }, [chat.id]);

  return (
    <div
      className="codex-thread flex-1 h-full flex min-h-0 overflow-hidden bg-canvas"
      data-empty={empty ? "true" : "false"}
    >
      <div className="flex min-w-0 flex-1 flex-col">
        <ThreadHeader
          find={find}
          chat={chat}
          projectName={projectName}
          projectStatus={projectStatus}
          actions={actions}
          onHamburger={onHamburger}
        />
        {actions && (
          <div className="workspace-action-toolbar relative z-30 flex flex-none justify-end border-b border-line px-2.5 py-1.5 md:hidden">
            {actions}
          </div>
        )}

        <div className="thread-stage-body relative">
          <MessageList
            status={status}
            locallyStartedTurn={locallyStartedTurn}
            handoff={handoff}
            streamingPresentation={streamingPresentation}
            blocks={blocks}
            hydratedTextPart={hydratedTextPart}
            hasOlder={hasOlder}
            loadingOlder={loadingOlder}
            error={error}
            chatId={chat.id}
            cwd={chat.cwd}
            scrollRef={scrollRef}
            contentRef={contentRef}
            bottomRef={bottomRef}
            onScroll={onScroll}
            onAnswerQuestion={onAnswerQuestion}
            onRespondInteraction={onRespondInteraction}
            onLoadOlder={onLoadOlder}
            hasNewer={hasNewer}
            loadingNewer={loadingNewer}
            onLoadNewer={onLoadNewer}
            revealT={revealT}
            onRewind={onRewind}
            expandWork={find.open}
            onToggleWork={onToggleWork}
          />
          {status === "loading" && blocks.length === 0 && <MessageSkeleton />}
          {empty && (
            <div className="absolute inset-0 flex flex-col overflow-y-auto py-4">
              <div className="my-auto w-full flex-none">
                <ThreadEmptyState />
                {!composer.text && (
                  <StarterPrompts starters={starters} onPick={onPickStarter} />
                )}
              </div>
            </div>
          )}
          {!empty && <div className="scroll-edge-top" aria-hidden="true" />}
          {!empty && !showJump && (
            <div className="scroll-edge-bottom" aria-hidden="true" />
          )}
          <ChatFindBar find={find} />
          {showJump && (
            <JumpToLatestButton
              running={status === "streaming"}
              onClick={onJumpToBottom}
            />
          )}
        </div>

        {status === "loading" ? (
          <ComposerSkeleton />
        ) : (
          <ChatComposer {...composer} />
        )}
      </div>
    </div>
  );
}
