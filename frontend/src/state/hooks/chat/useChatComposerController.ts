import { useStore } from "zustand";
import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import type { ChatStatus, QueuedPromptAttempt, RemotePromptQueue } from "../../../models/chat";
import { idService } from "../../../services/platform/idService.ts";
import { useAuthContext } from "../../context/AuthContext";
import { useConfirm } from "../../context/ConfirmContext";
import { chatAttachmentService } from "../../../services/chat/chatAttachmentService.ts";
import { chatComposerSessionStore } from "../../stores/chat/composerSessionStore";
import { promptQueueState } from "./promptQueueState";
import { runChatRewind } from "./chatRewindFlow";
import { useAttachmentUpload } from "./useAttachmentUpload";
import { useAutosizeTextarea } from "./useAutosizeTextarea";
import { useDragUpload } from "./useDragUpload";
import { useThreadScroll } from "./useThreadScroll";

export function useChatComposerController({
  chatId,
  eventCount,
  blockCount,
  status,
  canSendPrompt,
  sendPrompt,
  remoteQueue,
  rewind,
  stopActiveRun,
  refreshMeta,
  attachmentBasePath,
  projectId,
}: {
  chatId: string;
  eventCount: number;
  blockCount: number;
  status: ChatStatus;
  canSendPrompt: boolean;
  sendPrompt: (text: string, clientId?: string) => boolean;
  remoteQueue: RemotePromptQueue;
  rewind: (rewindBeforeTimestamp: number) => Promise<unknown>;
  stopActiveRun: () => Promise<void>;
  refreshMeta: (throwOnError?: boolean) => Promise<void>;
  attachmentBasePath: string;
  /**
   * Carried through to the upload hook so an extension can tell which
   * project's plugin an attachment belongs to.
   */
  projectId?: string;
}) {
  const confirm = useConfirm();
  const { auth } = useAuthContext();
  const attemptKey = JSON.stringify([(auth.email || auth.adminEmail || "").trim().toLowerCase(), chatId]);
  const getAttempt = () => chatComposerSessionStore.getState().queueAttempts.get(attemptKey);
  const setAttempt = (attempt: QueuedPromptAttempt | null) =>
    chatComposerSessionStore.getState().setQueueAttempt(attemptKey, attempt);
  // Keep the same client ID through a reload, but never replay user text
  // automatically if an acknowledgement could not be confirmed.
  const pendingQueue = useRef<string | null>(null);
  const [queuePending, setQueuePending] = useState(false);
  const [queueFeedback, setQueueFeedback] = useState<string | null>(() =>
    getAttempt() ? "Checking whether the server accepted your queued prompt…" : null
  );
  const [rewindPending, setRewindPending] = useState(false);
  const rewindPendingRef = useRef(false);
  // ChatContainer remounts on chat switch (it is keyed by chatId), so selecting
  // the active draft from the session store is what makes a half-typed message
  // survive leaving and returning to a chat.
  const text = useStore(
    chatComposerSessionStore,
    (state) => state.drafts.get(chatId) ?? "",
  );
  const setDraft = useStore(chatComposerSessionStore, (state) => state.setDraft);
  const setText = useCallback(
    (value: string | ((prev: string) => string)) => {
      const previous = chatComposerSessionStore.getState().drafts.get(chatId) ?? "";
      const next = typeof value === "function" ? value(previous) : value;
      setDraft(chatId, next);
    },
    [chatId, setDraft],
  );
  const fileInputRef = useRef<HTMLInputElement>(null);
  const { textareaRef, focusInput } = useAutosizeTextarea(text);
  const upload = useAttachmentUpload(chatId, attachmentBasePath, projectId);
  const drag = useDragUpload(upload.doUpload);
  const scroll = useThreadScroll(chatId, `${eventCount}:${blockCount}`);
  // The old browser queue has no branch or account ownership proof. Preserve
  // these local texts without automatically sending them on the new server
  // or after a rewind.
  const legacyPrompts = useStore(
    chatComposerSessionStore,
    (state) => state.promptQueues.get(chatId),
  ) ?? [];


  useEffect(() => {
    const request = getAttempt();
    if (!request) return;
    const resolution = promptQueueState.resolveAttempt(
      request.id, remoteQueue.outcome, remoteQueue.prompts, remoteQueue.accepted);
    if (resolution === "unknown") {
      if (remoteQueue.connected && pendingQueue.current === null) {
        setQueueFeedback("The queue could not be confirmed. Your draft is still here; check the queue before retrying.");
      }
      return;
    }
    setAttempt(null);
    pendingQueue.current = null;
    setQueuePending(false);
    if (resolution === "rejected") {
      setQueueFeedback("The server did not accept this queued prompt. Your draft is still here.");
      return;
    }
    setQueueFeedback(null);
    const paths = upload.attachments.map((attachment) => attachment.serverPath).filter(Boolean);
    if ((chatComposerSessionStore.getState().drafts.get(chatId) ?? "") === request.draft
      && (paths.length === 0 || paths.every((path, index) => request.attachmentPaths[index] === path)
        && paths.length === request.attachmentPaths.length)) {
      setText("");
      upload.clearAttachments();
    }
    scroll.unlockAutoScroll();
  }, [attemptKey, remoteQueue.connected, remoteQueue.outcome, remoteQueue.prompts, remoteQueue.accepted]);

  useEffect(() => {
    if (remoteQueue.connected || pendingQueue.current === null) return;
    pendingQueue.current = null;
    setQueuePending(false);
    setQueueFeedback("The connection closed before confirming your queued prompt. Check the queue before trying again.");
  }, [remoteQueue.connected]);

  const queue = {
    queuedPrompts: [...remoteQueue.prompts, ...legacyPrompts.map((prompt) => ({ ...prompt, localDraft: true }))],
    paused: remoteQueue.paused === true,
    feedback: queueFeedback,
    pending: queuePending,
    removeQueuedPrompt(id: string, localDraft: boolean) {
      if (!localDraft) {
        remoteQueue.remove(id);
        return;
      }
      const state = chatComposerSessionStore.getState();
      state.setQueuedPrompts(chatId, (state.promptQueues.get(chatId) ?? []).filter((prompt) => prompt.id !== id));
    },
    restoreQueuedDraft(id: string) {
      // An in-flight rewind restores its own draft after the server replies.
      if (rewindPendingRef.current) return;
      if (pendingQueue.current !== null || getAttempt() || upload.attachments.length
        || !chatComposerSessionStore.getState().restoreQueuedDraft(chatId, id)) {
        setQueueFeedback("Finish or clear the current draft before restoring an older queued prompt.");
        return;
      }
      setQueueFeedback(null);
      focusInput();
    },
    clearQueuedPrompts() {
      setAttempt(null);
      pendingQueue.current = null;
      setQueuePending(false);
      setQueueFeedback(null);
    },
    resume: remoteQueue.resume,
  };

  useEffect(() => {
    scroll.unlockAutoScroll();
  }, [chatId]);

  async function handleRewind(rewindBeforeTimestamp: number, promptText: string) {
    // Prevent duplicate local rewind dialogs. The server coordinates queue
    // suspension when the user confirms cancellation, and branch invalidation.
    if (rewindPendingRef.current) return;
    rewindPendingRef.current = true;
    setRewindPending(true);
    try {
      await runChatRewind({
        status,
        rewindBeforeTimestamp,
        promptText,
        confirm,
        stopAgent: stopActiveRun,
        rewind,
        clearQueuedPrompts: queue.clearQueuedPrompts,
        restorePrompt: setText,
        refreshMeta,
        onComplete: () => {
          scroll.unlockAutoScroll();
          setTimeout(() => {
            scroll.jumpToBottom();
            focusInput();
          }, 0);
        },
      });
    } finally {
      rewindPendingRef.current = false;
      setRewindPending(false);
    }
  }

  function handlePaste(event: ClipboardEvent) {
    const items = event.clipboardData?.items;
    if (!items) return;
    const files: File[] = [];
    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      if (item.kind === "file") {
        const file = item.getAsFile();
        if (file) files.push(file);
      }
    }
    if (files.length) {
      event.preventDefault();
      upload.doUpload(files);
    }
  }

  function handleSend() {
    if (upload.uploading || pendingQueue.current !== null || rewindPending
      || (status !== "streaming" && !canSendPrompt)) return;
    const userText = text.trim();
    const paths = upload.attachments
      .filter((attachment) => attachment.serverPath)
      .map((attachment) => attachment.serverPath);
    if (!userText && paths.length === 0) return;
    const finalText = paths.length
      ? chatAttachmentService.promptWithAttachments(userText, paths)
      : userText;

    const waiting = getAttempt();
    // A reload may have lost the attachment picker state while retaining the
    // draft and request ID. Never silently send that draft as a new message
    // with different attachments while its original request is unresolved.
    if (waiting?.draft === text && waiting.text !== finalText) {
      setQueueFeedback("The earlier queue request is unconfirmed and its attachments changed. Check the queue before sending this draft.");
      return;
    }
    if (status === "streaming" || promptQueueState.hasWaitingPrompt(remoteQueue.prompts)
      || waiting?.text === finalText) {
      if (!remoteQueue.connected) return;
      const id = waiting?.text === finalText ? waiting.id : idService.timeOrdered();
      // Persist before handing the message to the socket, so even a reload in
      // the send/ack gap retains the idempotency key.
      setAttempt({ id, text: finalText, draft: text, attachmentPaths: paths });
      pendingQueue.current = id;
      try {
        if (!remoteQueue.enqueue(finalText, id)) {
          setAttempt(waiting ?? null);
          pendingQueue.current = null;
          return;
        }
      } catch {
        pendingQueue.current = null;
        setQueueFeedback("The connection could not confirm this queued prompt. Your draft is still here.");
        return;
      }
      setQueuePending(true);
      setQueueFeedback(null);
      return;
    }
    if (!sendPrompt(finalText)) return;

    setText("");
    upload.clearAttachments();
    scroll.unlockAutoScroll();
    setTimeout(focusInput, 0);
  }

  function handleAnswerQuestion(answer: string): boolean {
    const sent = sendPrompt(answer);
    if (sent) scroll.unlockAutoScroll();
    return sent;
  }

  return {
    text,
    setText,
    textareaRef,
    fileInputRef,
    upload,
    drag,
    scroll,
    queue,
    handlePaste,
    handleSend,
    handleAnswerQuestion,
    handleRewind,
  };
}
