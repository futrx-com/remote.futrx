import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import { chatApi } from "../../../api/chatApi";
import { CHAT_INITIAL_TRANSCRIPT_TURN_LIMIT } from "../../../config/api.ts";
import type {
  ChatInteractionResponder,
  ChatStream,
} from "../../../types/chatApi";
import type {
  ChatEvent,
  ChatEventPage,
  ChatMeta,
  ChatRenderState,
  ChatStatus,
  HandoffCompaction,
  PromptOutcome,
  RemotePromptQueue,
  QueuedPrompt,
} from "../../../models/chat";
import { chatEventStateProjector } from "./chatEventStateProjector";
import type { ChatMessageBlock, HydratedTextPart } from "../../../models/chatMessage";
import { isTerminalTurnStatus } from "../../../services/chat/turnStatus.ts";
import { stopRunningChat } from "./stopRunningChat";
import { useChatTranscriptWindow } from "./useChatTranscriptWindow";

interface UseChatResult {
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
  sendPrompt: (text: string, clientId?: string) => boolean;
  remoteQueue: RemotePromptQueue;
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
export function useChat(chatId: string): UseChatResult {
  const [meta, setMeta] = useState<ChatMeta | null>(null);
  const [renderState, setRenderState] = useState<ChatRenderState>(() =>
    chatEventStateProjector.empty()
  );
  const [status, setStatus] = useState<ChatStatus>("loading");
  const [locallyStartedTurn, setLocallyStartedTurn] = useState(false);
  const [handoff, setHandoff] = useState<HandoffCompaction | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [wsReady, setWsReady] = useState(false);
  // True once this connection has received its sync event. Until then the run
  // state is unknown (the HTTP snapshot may be stale), so sends are held.
  const [synced, setSynced] = useState(false);
  const [remoteQueueState, setRemoteQueueState] = useState<{ prompts: QueuedPrompt[]; paused: boolean; accepted: string[] } | null>(null);
  const [remoteQueueOutcome, setRemoteQueueOutcome] = useState<PromptOutcome | null>(null);
  const [historyReadyForStream, setHistoryReadyForStream] = useState(false);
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
      chatEventStateProjector.latestSequence(events)
    );
    if (!bufferLiveEvents(events)) {
      setRenderState((current) => chatEventStateProjector.append(current, events));
    }
    setStatus((current) => chatEventStateProjector.statusAfter(events[events.length - 1], current));
    if (events.some((event) => event.type === "user" || event.type === "complete" || event.type === "error"
      || (event.type === "turn_status" && isTerminalTurnStatus(event.status)))) {
      setLocallyStartedTurn(false);
    }
  }, [bufferLiveEvents]);

  const enqueueEvent = useCallback((event: ChatEvent) => {
    pendingEventsRef.current.push(event);
    if (pendingFrameRef.current === null) {
      pendingFrameRef.current = requestAnimationFrame(flushPendingEvents);
    }
  }, [flushPendingEvents]);

  // Load metadata when chat id changes.
  useEffect(() => {
    let cancelled = false;
    setStatus("loading");
    setRemoteQueueState(null);
    setRemoteQueueOutcome(null);
    setHandoff(null);
    setLocallyStartedTurn(false);
    clearPendingEvents();
    setRenderState(chatEventStateProjector.empty());
    setMeta(null);
    setError(null);
    setWsReady(false);
    setSynced(false);
    setHistoryReadyForStream(false);
    lastSeqRef.current = 0;
    hydratedTextPartRef.current = null;

    (async () => {
      try {
        const [m, page] = await Promise.all([
          chatApi.fetch(chatId),
          chatApi.fetchTranscript(chatId, {
            limit: CHAT_INITIAL_TRANSCRIPT_TURN_LIMIT,
          }),
        ]);
        if (cancelled) return;
        lastSeqRef.current = Math.max(
          page.lastSeq,
          chatEventStateProjector.latestSequence(page.events)
        );
        const initialState = chatEventStateProjector.fromEvents(page.events, page);
        const tail = initialState.blocks.at(-1);
        const partIndex = tail?.type === "assistant" ? tail.parts.length - 1 : -1;
        hydratedTextPartRef.current = tail?.type === "assistant" && tail.parts[partIndex]?.kind === "text"
          ? { assistantT: tail.t, partIndex }
          : null;
        setRenderState(initialState);
        setHistoryReadyForStream(true);
        setMeta(m);
        // The server reports whether a run holds the lock right now. Seeding
        // from it keeps queued prompts from firing into a mid-run chat before
        // the socket's sync event corrects the status.
        setStatus(m.running ? "streaming" : "ready");
      } catch (e) {
        if (!cancelled) {
          setError((e as Error).message);
          setStatus("error");
        }
      }
    })();

    return () => { cancelled = true; };
  }, [chatId]);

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
        const page = await chatApi.fetchTranscript(streamChatId, { limit: CHAT_INITIAL_TRANSCRIPT_TURN_LIMIT });
        if (streamRef.current !== stream || generation !== historyGenerationRef.current) return;
        const suffix = eventsDuringRefresh.filter((event) => !event.seq || event.seq > page.lastSeq);
        lastSeqRef.current = Math.max(page.lastSeq, chatEventStateProjector.latestSequence(suffix));
        // A reload always shows the latest messages, leaving any window.
        resetWindow();
        setRenderState(chatEventStateProjector.append(chatEventStateProjector.fromEvents(page.events, page), suffix));
        hydratedTextPartRef.current = null;
        historyNeedsRefreshRef.current = false;
        setSynced(true);
      } catch (error) {
        if (streamRef.current === stream) setError((error as Error).message);
      } finally {
        if (generation === historyGenerationRef.current) refreshingHistory = false;
      }
    };

    reloadHistoryRef.current = refreshHistory;

    const stream = chatApi.openStream(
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
            const versionChanged = event.historyVersion && event.historyVersion !== historyVersionRef.current;
            if (versionChanged || (historyNeedsRefreshRef.current && !refreshingHistory)) {
              if (event.historyVersion) historyVersionRef.current = event.historyVersion;
              void refreshHistory();
            } else if (!refreshingHistory) setSynced(true);
            setStatus(event.running ? "streaming" : "ready");
            setHandoff(event.running ? event.handoff ?? null : null);
            if (!event.running) setLocallyStartedTurn(false);
            return;
          }
          if (
            event.type === "system" &&
            (event.subtype === "prompt_accepted" || event.subtype === "prompt_rejected")
          ) {
            // Legacy client acknowledgements are not transcript content.
            if (event.subtype === "prompt_rejected") setLocallyStartedTurn(false);
            return;
          }
          if (event.type === "system" && event.subtype === "prompt_queue") {
            const prompts = event.data?.prompts;
            if (Array.isArray(prompts)) {
              const accepted = event.data?.accepted;
              setRemoteQueueState({
                prompts: prompts as QueuedPrompt[],
                paused: event.data?.paused === true,
                accepted: Array.isArray(accepted) ? accepted as string[] : [],
              });
            }
            return;
          }
          if (
            event.type === "system" &&
            (event.subtype === "queue_prompt_accepted" || event.subtype === "queue_prompt_rejected")
          ) {
            const clientId = event.data?.clientId;
            if (typeof clientId === "string" && clientId) {
              setRemoteQueueOutcome({ clientId, accepted: event.subtype === "queue_prompt_accepted" });
            }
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
          setRemoteQueueState(null);
        },
      }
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
  }, [meta?.id, chatId, historyReadyForStream, resetOlderLoad, resetWindow]);

  const sendPrompt = useCallback((text: string, clientId?: string) => {
    const stream = streamRef.current;
    if (!wsReady || !synced || !stream?.isOpen) return false;
    if (status !== "ready") return false;
    setStatus("streaming");
    setLocallyStartedTurn(true);
    // A prompt belongs after the latest messages, not a window of old ones.
    if (isDetached()) void reloadHistoryRef.current?.();
    stream.sendPrompt(text, clientId);
    return true;
  }, [status, wsReady, synced, isDetached]);

  const cancel = useCallback(() => {
    const stream = streamRef.current;
    if (stream?.isOpen) stream.cancel();
  }, []);

  // WebSocket cancellation is only a request: the backend keeps its run lock
  // until the provider exits. Rewind must wait for that authoritative state.
  const stopActiveRun = useCallback(() => stopRunningChat({
    isRunning: async () => (await chatApi.fetch(chatId)).running === true,
    sendCancel: () => streamRef.current?.cancel() ?? false,
  }), [chatId]);

  const respondInteraction = useCallback<ChatInteractionResponder>((interactionId, method, intent) => {
    const stream = streamRef.current;
    if (!wsReady || !synced || !stream?.isOpen || status !== "streaming") return false;
    return stream.respondInteraction(interactionId, method, intent);
  }, [status, wsReady, synced]);

  const rewind = useCallback(async (rewindBeforeTimestamp: number) => {
    historyGenerationRef.current++;
    historyNeedsRefreshRef.current = true;
    setSynced(false);
    try {
      const res = await chatApi.rewind(chatId, rewindBeforeTimestamp);
      // The broadcast may already have refreshed this tab. Read the current
      // branch again rather than applying a potentially older HTTP snapshot.
      await reloadHistoryRef.current?.();
      setLocallyStartedTurn(false);
      return res;
    } catch (error) {
      await reloadHistoryRef.current?.();
      throw error;
    }
  }, [chatId]);

  const returnToLatest = useCallback(async () => {
    if (!isDetached()) return;
    await reloadHistoryRef.current?.();
  }, [isDetached]);

  const refreshMeta = useCallback(async (throwOnError = false) => {
    if (!chatId) return;
    try {
      const m = await chatApi.fetch(chatId);
      setMeta(m);
    } catch (error) {
      // Rewind reports refresh failures separately after the destructive action.
      if (throwOnError) throw error;
    }
  }, [chatId]);

  return {
    meta,
    blocks: renderState.blocks,
    hydratedTextPart: hydratedTextPartRef.current,
    eventCount: renderState.eventCount,
    hasOlder: renderState.hasOlder,
    loadingOlder,
    status,
    locallyStartedTurn,
    handoff,
    error,
    // Wait for the socket to synchronize before admitting a new prompt.
    canSendPrompt: wsReady && synced && status === "ready",
    sendPrompt,
    remoteQueue: {
      prompts: remoteQueueState?.prompts ?? [],
      accepted: remoteQueueState?.accepted ?? [],
      paused: remoteQueueState?.paused ?? false,
      connected: wsReady && synced && remoteQueueState !== null,
      outcome: remoteQueueOutcome,
      enqueue: (text, id) => streamRef.current?.queuePrompt(text, id) ?? false,
      remove: (id) => streamRef.current?.removeQueuedPrompt(id) ?? false,
      resume: () => streamRef.current?.resumePromptQueue() ?? false,
    },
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
