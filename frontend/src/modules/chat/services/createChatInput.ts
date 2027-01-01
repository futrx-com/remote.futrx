import type { ChatMeta, CreateChatInput } from "@/modules/chat/models/chat.ts";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import type { UserSettings } from "@/modules/settings/models/settings.ts";
import {
  chatPreferenceState,
  type SavedChatPreferences,
} from "@/modules/chat/services/chatPreferenceState.ts";
import {
  resolveProviderAccountId,
  resolveRememberedAccountId,
} from "@/core/services/harnessAccountSelectionService.ts";

type ChatPreferences = UserSettings["chat"];

/**
 * The create-chat payload seeded from the user's saved chat preferences. A
 * known provider status repairs a deleted or cross-provider remembered account
 * before the new chat is persisted.
 *
 * When the saved provider has no account this user may use (an administrator
 * assigns accounts per user), the chat starts with one they can use instead
 * of one the server would refuse: the provider and account of their most
 * recently active usable chat, else their most recently added account, else
 * the first usable provider. While provider status is still loading the saved
 * preferences are sent unchanged.
 *
 * A loose chat omits projectId entirely rather than sending it as undefined:
 * every field on CreateChatInput is optional, so an explicit undefined and an
 * absent key serialize differently once the payload reaches JSON.
 */
export function createChatInput(
  settings: SavedChatPreferences,
  projectId?: string,
  authProviders: readonly AgentAuthProvider[] = [],
  recentChats: readonly ChatMeta[] = [],
): CreateChatInput {
  const saved = chatPreferenceState.defaultsFor(settings, projectId);
  const chat = usablePreferences(
    saved,
    !!projectId,
    authProviders,
    recentChats,
  );
  return {
    provider: chat.provider,
    accountId: resolveRememberedAccountId(
      authProviders,
      chat.provider,
      chat.accountId,
    ),
    model: chat.model,
    mode: chat.mode,
    reasoningEffort: chat.reasoningEffort,
    serviceTier: chat.serviceTier,
    approvalPolicy: chat.approvalPolicy,
    sandboxPolicy: chat.sandboxPolicy,
    ...(projectId ? { projectId } : {}),
  };
}

/**
 * The saved preferences when their provider is usable (or status is not
 * known yet); otherwise the same preferences moved to a usable provider. The
 * model, effort and tier belong to a provider, so they come from the recent
 * chat that was chosen, or reset to the new provider's defaults.
 */
function usablePreferences(
  saved: ChatPreferences,
  inProject: boolean,
  authProviders: readonly AgentAuthProvider[],
  recentChats: readonly ChatMeta[],
): ChatPreferences {
  const usable = authProviders.filter((entry) =>
    canStartChat(entry, inProject),
  );
  const savedStatus = authProviders.find(
    (entry) => entry.provider === saved.provider,
  );
  if (!savedStatus || usable.includes(savedStatus) || usable.length === 0)
    return saved;

  const recent = mostRecentUsableChat(recentChats, usable, inProject);
  if (recent?.provider) {
    return {
      ...saved,
      provider: recent.provider,
      accountId: recent.accountId ?? "",
      model: recent.model ?? "",
      reasoningEffort: recent.reasoningEffort ?? "",
      serviceTier: recent.serviceTier ?? "",
    };
  }
  const added = mostRecentlyAddedAccount(usable);
  const fallback = added?.provider ?? usable[0];
  return {
    ...saved,
    provider: fallback.provider as ChatPreferences["provider"],
    accountId:
      added?.accountId ??
      resolveProviderAccountId(fallback.status.accounts, ""),
    model: "",
    reasoningEffort: "",
    serviceTier: "",
  };
}

/** Whether the user may start a chat of this kind with the provider. */
function canStartChat(entry: AgentAuthProvider, inProject: boolean): boolean {
  const scope = inProject ? "project" : "host";
  return entry.status.authenticated && entry.executionScopes.includes(scope);
}

/**
 * The most recently active chat of the same kind (project or loose) whose
 * provider is usable, and whose account, when it names one, is still visible.
 */
function mostRecentUsableChat(
  chats: readonly ChatMeta[],
  usable: readonly AgentAuthProvider[],
  inProject: boolean,
): ChatMeta | undefined {
  let best: ChatMeta | undefined;
  for (const chat of chats) {
    if (!!chat.projectId !== inProject) continue;
    const entry = usable.find((item) => item.provider === chat.provider);
    if (!entry) continue;
    if (
      chat.accountId &&
      !entry.status.accounts?.items.some((item) => item.id === chat.accountId)
    )
      continue;
    const at = chat.lastMessageAt || chat.createdAt;
    if (!best || at > (best.lastMessageAt || best.createdAt)) best = chat;
  }
  return best;
}

/** The usable account signed in most recently, by its validation time. */
function mostRecentlyAddedAccount(
  usable: readonly AgentAuthProvider[],
): { provider: AgentAuthProvider; accountId: string } | undefined {
  let best:
    { provider: AgentAuthProvider; accountId: string; at: number } | undefined;
  for (const provider of usable) {
    for (const account of provider.status.accounts?.items ?? []) {
      const at = Date.parse(account.validatedAt ?? "");
      if (Number.isNaN(at)) continue;
      if (!best || at > best.at) best = { provider, accountId: account.id, at };
    }
  }
  return best;
}
