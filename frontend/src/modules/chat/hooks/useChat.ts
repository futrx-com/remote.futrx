import { backgroundActivity } from "@/modules/chat/services/backgroundActivity.ts";
import type { BackgroundActivity } from "@/modules/chat/models/backgroundTask.ts";
import { useMemo, useCallback, useEffect, useRef, useState } from "react";
import { createChatSession } from "@/modules/chat/services/chatSession";
import { restoreChatDraft } from "@/modules/chat/state/persistent/restoreChatDraft";
import { CHAT_INITIAL_TRANSCRIPT_TURN_LIMIT } from "@/modules/chat/constants/transcript";

import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";
import type { ChatStream } from "@/modules/chat/models/chatStream.ts";
import type {
  ChatEvent,
  ChatEventPage,
  ChatMeta,
  ChatRenderState,
  ChatStatus,
  HandoffCompaction,
  PromptOutcome,
} from "@/modules/chat/models/chat.ts";
import { chatEventStateProjector } from "@/modules/chat/services/chatEventStateProjector.ts";
import type {
  ChatMessageBlock,
  HydratedTextPart,
} from "@/modules/chat/models/chatMessage.ts";
import { isTerminalTurnStatus } from "@/modules/chat/services/turnStatus.ts";
import { stopRunningChat } from "@/modules/chat/services/stopRunningChat.ts";
import { useChatTranscriptWindow } from "@/modules/chat/hooks/useChatTranscriptWindow.ts";

interface UseChatResult {
  background: BackgroundActivity;
  meta: ChatMeta | null;
  blocks: ChatMessageBlock[];
  hydratedTextPart: HydratedTextPart | null;
  eventCount: number;
  hasOlder: boolean;
  loadingOlder: boolean;
  status: ChatStatus;
  locallyStartedTurn: boolean;
  handoff: HandoffCompaction | null;
  error: string | null;
  canSendPrompt: boolean;
  connected: boolean;
  sendPrompt: (text: string, clientId?: string) => boolean;
  promptOutcome: PromptOutcome | null;
  cancel: () => void;
  stopActiveRun: () => Promise<void>;
  respondInteraction: ChatInteractionResponder;
  rewind: (beforeT: number) => Promise<ChatEventPage>;
  loadOlder: () => Promise<void>;
  /** Newer messages exist below a window opened by `showAround`. */
  hasNewer: boolean;
  loadingNewer: boolean;
  /** Load the turns around event `seq` when they are not loaded yet. */
  showAround: (seq: number) => Promise<void>;
  loadNewer: () => Promise<void>;
  /** Leave a window of older messages for the live conversation. */
  returnToLatest: () => Promise<void>;
  refreshMeta: (throwOnError?: boolean) => Promise<void>;
}

/**
 * useChat — load chat metadata and a bounded transcript page, then open a
 * streaming WS after the latest applied sequence so history and live events
 * meet without a gap.
 */
interface ChatOptions {
  origin?: string;
  revision?: number;
  restoreCanceledPrompt?: (id: string, text: string) => void;
}

export function useChat(
  chatId: string,
  { origin, revision, restoreCanceledPrompt }: ChatOptions = {},
): UseChatResult {
  const chatService = useMemo(() => createChatSession(origin), [origin]);
  const restoreDraft = useRef(restoreCanceledPrompt);
  restoreDraft.current = restoreCanceledPrompt;
  const [meta, setMeta] = useState<ChatMeta | null>(null);
  const [renderState, setRenderState] = useState<ChatRenderState>(() =>
    chatEventStateProjector.empty(),
  );
  const [status, setStatus] = useState<ChatStatus>("loading");
  const [locallyStartedTurn, setLocallyStartedTurn] = useState(false);
  const [handoff, setHandoff] = useState<HandoffCompaction | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [wsReady, setWsReady] = useState(false);
  // True once this connection has received its sync event. Until then the run
  // state is unknown (the HTTP snapshot may be stale), so sends are held.
  const [synced, setSynced] = useState(false);
  const [promptOutcome, setPromptOutcome] = useState<PromptOutcome | null>(
    null,
  );
  const [loadedSession, setLoadedSession] = useState<{
    service: typeof chatService;
    chatId: string;
    revision?: number;
  }>();
  const historyReadyForStream =
    loadedSession?.service === chatService &&
    loadedSession.chatId === chatId &&
    loadedSession.revision === revision;
  const streamRef = useRef<ChatStream | null>(null);
  const pendingEventsRef = useRef<ChatEvent[]>([]);
  const pendingFrameRef = useRef<number | null>(null);
  const lastSeqRef = useRef(0);
  const historyVersionRef = useRef<string | null>(null);
  const historyGenerationRef = useRef(0);
  const historyNeedsRefreshRef = useRef(false);
  const reloadHistoryRef = useRef<(() => Promise<void>) | null>(null);
  const hydratedTextPartRef = useRef<HydratedTextPart | null>(null);

  const {
    loadingOlder,
    loadOlder,
    hasNewer,
    loadingNewer,
    showAround,
    loadNewer,
    isDetached,
    bufferLiveEvents,
    resetWindow,
    resetOlderLoad,
  } = useChatTranscriptWindow({
    chatService,
    chatId,
    renderState,
    setRenderState,
    historyGenerationRef,
    historyNeedsRefreshRef,
  });

  // The socket keeps these callbacks for the life of its connection. Read
  // mutable state through refs and apply changes with setState updaters.
  const clearPendingEvents = useCallback(() => {
    if (pendingFrameRef.current !== null) {
      cancelAnimationFrame(pendingFrameRef.current);
      pendingFrameRef.current = null;
    }
    pendingEventsRef.current = [];
  }, []);

  const flushPendingEvents = useCallback(() => {
    pendingFrameRef.current = null;
    const events = pendingEventsRef.current;
    if (events.length === 0) return;
    pendingEventsRef.current = [];
    lastSeqRef.current = Math.max(
      lastSeqRef.current,
      chatEventStateProjector.latestSequence(events),
    );
    if (!bufferLiveEvents(events)) {
      setRenderState((current) =>
        chatEventStateProjector.append(current, events),
      );
    }
    setStatus((current) =>
      chatEventStateProjector.statusAfter(events[events.length - 1], current),
    );
    if (
      events.some(
        (event) =>
          event.type === "user" ||
          event.type === "complete" ||
          event.type === "error" ||
          (event.type === "turn_status" && isTerminalTurnStatus(event.status)),
      )
    ) {
      setLocallyStartedTurn(false);
    }
  }, [bufferLiveEvents]);

  const enqueueEvent = useCallback(
    (event: ChatEvent) => {
      pendingEventsRef.current.push(event);
      if (pendingFrameRef.current === null) {
        pendingFrameRef.current = requestAnimationFrame(flushPendingEvents);
      }
    },
    [flushPendingEvents],
  );

  // Load metadata when chat id changes.
  useEffect(() => {
    let cancelled = false;
    setStatus("loading");
    setHandoff(null);
    setLocallyStartedTurn(false);
    clearPendingEvents();
    setRenderState(chatEventStateProjector.empty());
    setMeta(null);
    setError(null);
    setWsReady(false);
    setSynced(false);
    setPromptOutcome(null);
    setLoadedSession(undefined);
    lastSeqRef.current = 0;
    hydratedTextPartRef.current = null;
    if (!chatId) return;

    (async () => {
      try {
        const [m, page] = await Promise.all([
          chatService.fetch(chatId),
          chatService.fetchTranscript(chatId, {
            limit: CHAT_INITIAL_TRANSCRIPT_TURN_LIMIT,
          }),
        ]);
        if (cancelled) return;
        lastSeqRef.current = Math.max(
          page.lastSeq,
          chatEventStateProjector.latestSequence(page.events),
        );
        const initialState = chatEventStateProjector.fromEvents(
          page.events,
          page,
        );
        const tail = initialState.blocks.at(-1);
        const partIndex =
          tail?.type === "assistant" ? tail.parts.length - 1 : -1;
        hydratedTextPartRef.current =
          tail?.type === "assistant" && tail.parts[partIndex]?.kind === "text"
            ? { assistantT: tail.t, partIndex }
            : null;
        setRenderState(initialState);
        setLoadedSession({ service: chatService, chatId, revision });
        setMeta(m);
        // The server reports whether a run holds the lock right now. Seeding
        // from it keeps queued prompts from firing into a mid-run chat before
        // the socket's sync event corrects the status.
        setStatus(m.running ? "streaming" : "ready");
      } catch (e) {
        if (!cancelled) {
          setError(e instanceof Error ? e.message : String(e));
          setStatus("error");
        }
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [chatId, chatService, revision]);

  // Open WS after the first transcript page establishes the latest sequence.
  useEffect(() => {
    if (!meta || meta.id !== chatId || !historyReadyForStream) return;
    const streamChatId = meta.id;
    setWsReady(false);

    let refreshingHistory = false;
    let eventsDuringRefresh: ChatEvent[] = [];
    const refreshHistory = async () => {
      const generation = ++historyGenerationRef.current;
      historyNeedsRefreshRef.current = true;
      resetOlderLoad();
      refreshingHistory = true;
      eventsDuringRefresh = [];
      clearPendingEvents();
      setSynced(false);
      try {
        const page = await chatService.fetchTranscript(streamChatId, {
          limit: CHAT_INITIAL_TRANSCRIPT_TURN_LIMIT,
        });
        if (
          streamRef.current !== stream ||
          generation !== historyGenerationRef.current
        )
          return;
        const suffix = eventsDuringRefresh.filter(
          (event) => !event.seq || event.seq > page.lastSeq,
        );
        lastSeqRef.current = Math.max(
          page.lastSeq,
          chatEventStateProjector.latestSequence(suffix),
        );
        // A reload always shows the latest messages, leaving any window.
        resetWindow();
        setRenderState(
          chatEventStateProjector.append(
            chatEventStateProjector.fromEvents(page.events, page),
            suffix,
          ),
        );
        hydratedTextPartRef.current = null;
        historyNeedsRefreshRef.current = false;
        setSynced(true);
      } catch (error) {
        if (streamRef.current === stream)
          setError(error instanceof Error ? error.message : String(error));
      } finally {
        if (generation === historyGenerationRef.current)
          refreshingHistory = false;
      }
    };

    reloadHistoryRef.current = refreshHistory;

    const stream = chatService.openStream(
      streamChatId,
      () => lastSeqRef.current,
      {
        onOpen: () => {
          if (streamRef.current !== stream) return;
          setError(null);
          clearPendingEvents();
          setSynced(false);
          setWsReady(true);
        },
        onEvent: (event) => {
          if (streamRef.current !== stream) return;
          if (event.type === "system" && event.subtype === "history_reset") {
            void refreshHistory();
            return;
          }
          if (event.type === "sync") {
            if (
              historyNeedsRefreshRef.current ||
              (event.historyVersion &&
                event.historyVersion !== historyVersionRef.current)
            ) {
              historyVersionRef.current = event.historyVersion ?? null;
              void refreshHistory();
            } else if (!refreshingHistory) setSynced(true);
            setStatus(event.running ? "streaming" : "ready");
            setHandoff(event.running ? (event.handoff ?? null) : null);
            if (!event.running) setLocallyStartedTurn(false);
            return;
          }
          if (
            event.type === "system" &&
            (event.subtype === "prompt_accepted" ||
              event.subtype === "prompt_rejected")
          ) {
            // Transient per-connection ack for a tracked prompt. Routed to the
            // queue instead of the projector: it is not transcript content and
            // must not influence the streaming status.
            const clientId = event.data?.clientId;
            if (typeof clientId === "string" && clientId) {
              setPromptOutcome({
                clientId,
                accepted: event.subtype === "prompt_accepted",
              });
            }
            if (event.subtype === "prompt_rejected")
              setLocallyStartedTurn(false);
            return;
          }
          if (event.type === "system" && event.subtype === "prompt_canceled") {
            // The run was stopped before the prompt reached the chat. Give it
            // back to the composer unless something new was typed meanwhile.
            if (event.text)
              (restoreDraft.current ?? restoreChatDraft)?.(chatId, event.text);
            return;
          }
          if (refreshingHistory) eventsDuringRefresh.push(event);
          else enqueueEvent(event);
        },
        onClose: () => {
          if (streamRef.current !== stream) return;
          setHandoff(null);
          setWsReady(false);
          setSynced(false);
        },
      },
    );
    streamRef.current = stream;

    return () => {
      if (streamRef.current === stream) streamRef.current = null;
      reloadHistoryRef.current = null;
      historyGenerationRef.current++;
      setWsReady(false);
      setSynced(false);
      clearPendingEvents();
      stream.close();
    };
  }, [
    meta?.id,
    chatId,
    chatService,
    revision,
    historyReadyForStream,
    resetOlderLoad,
    resetWindow,
  ]);

  const sendPrompt = useCallback(
    (text: string, clientId?: string) => {
      const stream = streamRef.current;
      if (!wsReady || !synced || !stream?.isOpen) return false;
      if (!historyReadyForStream || status !== "ready") return false;
      if (!stream.sendPrompt(text, clientId)) return false;
      setStatus("streaming");
      setLocallyStartedTurn(true);
      // A prompt belongs after the latest messages, not a window of old ones.
      if (isDetached()) void reloadHistoryRef.current?.();
      return true;
    },
    [status, wsReady, synced, isDetached, historyReadyForStream],
  );

  const cancel = useCallback(() => {
    const stream = streamRef.current;
    if (stream?.isOpen) stream.cancel();
  }, []);

  // WebSocket cancellation is only a request: the backend keeps its run lock
  // until the provider exits. Rewind must wait for that authoritative state.
  const stopActiveRun = useCallback(
    () =>
      stopRunningChat({
        isRunning: async () =>
          (await chatService.fetch(chatId)).running === true,
        sendCancel: () => streamRef.current?.cancel() ?? false,
      }),
    [chatId, chatService],
  );

  const respondInteraction = useCallback<ChatInteractionResponder>(
    (interactionId, method, intent) => {
      const stream = streamRef.current;
      if (
        !historyReadyForStream ||
        !wsReady ||
        !synced ||
        !stream?.isOpen ||
        status !== "streaming"
      )
        return false;
      return stream.respondInteraction(interactionId, method, intent);
    },
    [status, wsReady, synced, historyReadyForStream],
  );

  const rewind = useCallback(
    async (rewindBeforeTimestamp: number) => {
      historyGenerationRef.current++;
      historyNeedsRefreshRef.current = true;
      setSynced(false);
      try {
        const res = await chatService.rewind(chatId, rewindBeforeTimestamp);
        // The broadcast may already have refreshed this tab. Read the current
        // branch again rather than applying a potentially older HTTP snapshot.
        await reloadHistoryRef.current?.();
        setLocallyStartedTurn(false);
        return res;
      } catch (error) {
        await reloadHistoryRef.current?.();
        throw error;
      }
    },
    [chatId, chatService],
  );

  const returnToLatest = useCallback(async () => {
    if (!isDetached()) return;
    await reloadHistoryRef.current?.();
  }, [isDetached]);

  const refreshMeta = useCallback(
    async (throwOnError = false) => {
      if (!chatId) return;
      try {
        const m = await chatService.fetch(chatId);
        setMeta(m);
      } catch (error) {
        // Rewind reports refresh failures separately after the destructive action.
        if (throwOnError) throw error;
      }
    },
    [chatId, chatService],
  );

  return {
    meta,
    blocks: renderState.blocks,
    background: useMemo(
      () =>
        backgroundActivity(
          renderState.events,
          !hasNewer && wsReady && synced && status === "streaming",
        ),
      [hasNewer, renderState.events, wsReady, synced, status],
    ),
    hydratedTextPart: hydratedTextPartRef.current,
    eventCount: renderState.eventCount,
    hasOlder: renderState.hasOlder,
    loadingOlder,
    status,
    locallyStartedTurn,
    handoff,
    error,
    // Wait for the socket to synchronize before admitting a new prompt.
    connected: wsReady && synced && historyReadyForStream,
    canSendPrompt:
      wsReady && synced && status === "ready" && historyReadyForStream,
    sendPrompt,
    promptOutcome,
    cancel,
    stopActiveRun,
    respondInteraction,
    rewind,
    loadOlder,
    hasNewer,
    loadingNewer,
    showAround,
    loadNewer,
    returnToLatest,
    refreshMeta,
  };
}
