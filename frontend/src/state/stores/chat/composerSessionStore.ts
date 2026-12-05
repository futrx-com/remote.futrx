import { createStore } from "zustand/vanilla";
import type {
  ChatComposerSessionStoreActions,
  ChatComposerSessionStoreState,
  ComposerSessionStorage,
  PersistedComposerSession,
  QueuedPrompt,
  QueuedPromptAttempt,
} from "../../../models/chat";
import { SESSION_STORAGE_KEYS } from "../../../config/storageKeys.ts";

// Composer drafts and unconfirmed request IDs survive a reload in this tab.
// Previous-version browser queues are kept as reviewable drafts; only the
// server owns the current queue. Storage failures degrade to memory-only.
export function createChatComposerSessionStore(
  storage: ComposerSessionStorage | null = defaultStorage(),
) {
  const hydrated = hydrate(storage);
  return createStore<ChatComposerSessionStoreState & ChatComposerSessionStoreActions>()(
    (set, get) => ({
      ...hydrated,
      setDraft: (chatId, text) => set((state) => {
        const drafts = new Map(state.drafts);
        if (text) drafts.set(chatId, text);
        else drafts.delete(chatId);
        persist(storage, drafts, state.promptQueues, state.queueAttempts);
        return { drafts };
      }),
      setQueuedPrompts: (chatId, prompts) => set((state) => {
        const promptQueues = new Map(state.promptQueues);
        if (prompts.length) promptQueues.set(chatId, prompts);
        else promptQueues.delete(chatId);
        persist(storage, state.drafts, promptQueues, state.queueAttempts);
        return { promptQueues };
      }),
      restoreQueuedDraft: (chatId, id) => {
        const state = get();
        if (state.drafts.get(chatId)?.trim()) return false;
        const source = state.promptQueues.get(chatId) ?? [];
        const restored = source.find((prompt) => prompt.id === id);
        if (!restored) return false;
        const drafts = new Map(state.drafts).set(chatId, restored.text);
        const remaining = source.filter((prompt) => prompt.id !== id);
        const promptQueues = new Map(state.promptQueues);
        if (remaining.length) promptQueues.set(chatId, remaining);
        else promptQueues.delete(chatId);
        persist(storage, drafts, promptQueues, state.queueAttempts);
        set({ drafts, promptQueues });
        return true;
      },
      setQueueAttempt: (key, attempt) => set((state) => {
        const queueAttempts = new Map(state.queueAttempts);
        if (attempt) queueAttempts.set(key, attempt);
        else queueAttempts.delete(key);
        persist(storage, state.drafts, state.promptQueues, queueAttempts);
        return { queueAttempts };
      }),
    }),
  );
}

function hydrate(storage: ComposerSessionStorage | null): Pick<
  ChatComposerSessionStoreState,
  "drafts" | "promptQueues" | "queueAttempts"
> {
  const drafts = new Map<string, string>();
  const promptQueues = new Map<string, QueuedPrompt[]>();
  const queueAttempts = new Map<string, QueuedPromptAttempt>();
  if (!storage) return { drafts, promptQueues, queueAttempts };

  try {
    const raw = storage.getItem(SESSION_STORAGE_KEYS.composerSession);
    if (!raw) return { drafts, promptQueues, queueAttempts };
    const parsed = JSON.parse(raw) as Partial<PersistedComposerSession> | null;
    for (const [chatId, text] of Object.entries(parsed?.drafts ?? {})) {
      if (typeof text === "string" && text) drafts.set(chatId, text);
    }
    for (const [chatId, prompts] of Object.entries(parsed?.queues ?? {})) {
      const valid = (Array.isArray(prompts) ? prompts : []).filter(
        (prompt): prompt is QueuedPrompt =>
          !!prompt && typeof prompt.id === "string" && typeof prompt.text === "string",
      );
      if (valid.length) promptQueues.set(chatId, valid);
    }
    for (const [key, attempt] of Object.entries(parsed?.attempts ?? {})) {
      if (attempt && typeof attempt.id === "string" && typeof attempt.text === "string"
        && typeof attempt.draft === "string" && Array.isArray(attempt.attachmentPaths)
        && attempt.attachmentPaths.every((path) => typeof path === "string")) {
        queueAttempts.set(key, attempt);
      }
    }
  } catch {
    // Corrupt or unreadable snapshot — start clean.
  }
  return { drafts, promptQueues, queueAttempts };
}

function persist(
  storage: ComposerSessionStorage | null,
  drafts: ReadonlyMap<string, string>,
  promptQueues: ReadonlyMap<string, QueuedPrompt[]>,
  queueAttempts: ReadonlyMap<string, QueuedPromptAttempt>,
): void {
  if (!storage) return;
  try {
    const snapshot: PersistedComposerSession = {
      drafts: Object.fromEntries(drafts),
      queues: Object.fromEntries(promptQueues),
      ...(queueAttempts.size ? { attempts: Object.fromEntries(queueAttempts) } : {}),
    };
    storage.setItem(SESSION_STORAGE_KEYS.composerSession, JSON.stringify(snapshot));
  } catch {
    // Quota or privacy-mode failures fall back to in-memory behavior.
  }
}

function defaultStorage(): ComposerSessionStorage | null {
  try {
    return typeof window === "undefined" ? null : window.sessionStorage;
  } catch {
    return null;
  }
}

// ChatContainer remounts when the active chat changes, so composer state must
// outlive the component tree. Backed by per-tab sessionStorage so it also
// survives reloads within the browser session.
export const chatComposerSessionStore = createChatComposerSessionStore();
