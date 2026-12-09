import type { ComponentChildren, RefObject } from "preact";
import { useMemo } from "preact/hooks";
import { THREAD_STARTER_SETS } from "../../config/chat";
import type { ChatMeta, ChatStatus } from "../../models/chat";
import type { ChatMessageBlock, HydratedTextPart } from "../../models/chatMessage";
import type { ChatFind } from "../../state/hooks/chat/useChatFind";
import { ChatComposer, type ChatComposerProps } from "./composer/ChatComposer";
import { ChatFindBar } from "./find/ChatFindBar";
import { JumpToLatestButton } from "./messages/JumpToLatestButton";
import { MessageList } from "./messages/MessageList";
import { ThreadHeader } from "./header/ThreadHeader";
import { ThreadEmptyState } from "./messages/ThreadEmptyState";
import { StarterPrompts } from "./messages/StarterPrompts";
import type { ProjectStatus } from "../../models/project";
import type { ChatInteractionResponder } from "../../types/chatApi";

export function ChatThread({
  chat,
  find,
  blocks,
  hydratedTextPart,
  hasOlder,
  loadingOlder,
  status,
  locallyStartedTurn,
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
  error: string | null;
  composer: ChatComposerProps;
  showJump: boolean;
  scrollRef: RefObject<HTMLDivElement>;
  contentRef: RefObject<HTMLDivElement>;
  bottomRef: RefObject<HTMLDivElement>;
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
  actions: ComponentChildren;
  projectName?: string;
  projectStatus?: ProjectStatus;
  streamingPresentation: "blocks" | "tokens";
  /** Holds the thread's scroll position while a work log opens or closes. */
  onToggleWork: () => void;
  onPickStarter: (prompt: string) => void;
}) {
  const empty = status === "ready" && blocks.length === 0 && !hasOlder && !hasNewer && !error;

  const starters = useMemo(() => {
    const sets = THREAD_STARTER_SETS;
    return sets[Math.floor(Math.random() * sets.length)];
  }, [chat.id]);

  return (
    <div class="codex-thread flex-1 h-full flex min-h-0 overflow-hidden bg-canvas" data-empty={empty ? "true" : "false"}>
      <div class="flex min-w-0 flex-1 flex-col">
        <ThreadHeader
          chat={chat}
          projectName={projectName}
          projectStatus={projectStatus}
          actions={actions}
          onHamburger={onHamburger}
        />
        {actions && (
          <div class="workspace-action-toolbar relative z-30 flex flex-none justify-end border-b border-line px-2.5 py-1.5 md:hidden">
            {actions}
          </div>
        )}

        <div class="thread-stage-body relative">
          <MessageList
            status={status}
            locallyStartedTurn={locallyStartedTurn}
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
          {empty && (
            <div class="absolute inset-0 flex flex-col overflow-y-auto py-4">
              <div class="my-auto w-full flex-none">
                <ThreadEmptyState />
                {!composer.text && <StarterPrompts starters={starters} onPick={onPickStarter} />}
              </div>
            </div>
          )}
          {!empty && <div class="scroll-edge-top" aria-hidden="true" />}
          {!empty && <div class="scroll-edge-bottom" aria-hidden="true" />}
          <ChatFindBar find={find} />
          {showJump && <JumpToLatestButton onClick={onJumpToBottom} />}
        </div>

        {status !== "loading" && <ChatComposer {...composer} />}

      </div>
    </div>
  );
}
