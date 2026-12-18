import { useEffect, useMemo } from "react";
import {
  accountsForProvider,
  canUseAccount,
  resolveProviderAccountId,
} from "@/core/services/harnessAccountSelectionService";
import { harnessAuthRegistryService } from "@/core/services/harnessAuthRegistryService";
import { useCapabilityCatalog } from "@/modules/chat/hooks/useCapabilityCatalog";
import { agentCapabilityState } from "@/modules/chat/services/agentCapabilityState";
import { chatPreferenceState } from "@/modules/chat/services/chatPreferenceState";
import { createChatInput } from "@/modules/chat/services/createChatInput";
import type { ChatMeta, UpdateChatInput } from "@/modules/chat/models/chat";
import { useHarnessAuthRegistry } from "@/modules/harnesses/hooks/useHarnessAuthRegistry";
import type { UserSettings } from "@/modules/settings/models/settings";
import type { UserSettingsContextValue } from "@/modules/settings/models/userSettingsContext";

interface MobileChatAgentOptions {
  userId: string;
  /** The open chat; undefined while drafting a new one. */
  chat?: ChatMeta;
  loadedMeta: ChatMeta | null;
  projectId?: string;
  running: boolean;
  settings: UserSettings;
  setChatSettings: UserSettingsContextValue["setChatSettings"];
  patchChat: (patch: UpdateChatInput, id: string) => Promise<void>;
  onError: (reason: unknown) => void;
}

/**
 * The provider, account and model of the open or drafted chat. The rules are
 * the web composer's; this hook only feeds them from the chosen server.
 */
export function useMobileChatAgent({
  userId,
  chat,
  loadedMeta,
  projectId,
  running,
  settings,
  setChatSettings,
  patchChat,
  onError,
}: MobileChatAgentOptions) {
  const registry = useHarnessAuthRegistry(true);
  const auth = { providers: registry.providers, checked: registry.checked };
  const { catalog, loading, error } = useCapabilityCatalog(userId, projectId);
  useEffect(() => {
    const message = registry.error || error;
    if (message) onError(Error(message));
  }, [registry.error, error]);

  const defaults = projectId ? settings.projectChat : settings.chat;
  const draft = createChatInput(settings, projectId, auth.providers);
  const current = chat
    ? chatPreferenceState.resolveMeta(chat, loadedMeta, defaults)
    : {
        provider: defaults.provider,
        accountId: draft.accountId ?? "",
        model: defaults.model,
      };
  const { provider, accountId, model } = current;

  const unavailable = useMemo(
    () =>
      agentCapabilityState.unavailableProviders(
        auth.providers,
        auth.checked,
        catalog,
      ),
    [auth.providers, auth.checked, catalog],
  );
  const { providerOptions, modelOptions } = agentCapabilityState.resolve(
    catalog,
    provider,
    model,
    loading,
    unavailable,
    harnessAuthRegistryService.listedProviders(auth.providers),
  );

  const accounts = (target: string) =>
    accountsForProvider(auth.providers, target);

  /** The account a model from `target` would run under. */
  const accountFor = (target: string) =>
    resolveProviderAccountId(
      accounts(target),
      target === provider ? accountId : "",
    );

  const effectiveAccountId = accountFor(provider);
  const summary = [
    providerOptions.find((option) => option.value === provider)?.label,
    accounts(provider)?.items.find((item) => item.id === effectiveAccountId)
      ?.label,
    modelOptions.find((option) => option.value === model)?.label ||
      model ||
      "Auto",
  ]
    .filter(Boolean)
    .join(" · ");

  /** Returns false when the choice cannot be made. */
  async function choose(next: {
    provider: string;
    model: string;
    accountId?: string;
  }) {
    const nextAccountId = next.accountId ?? accountFor(next.provider);
    if (
      running ||
      loading ||
      unavailable[next.provider] ||
      !canUseAccount(accounts(next.provider), nextAccountId)
    )
      return false;
    const change = chatPreferenceState.agentChange(
      { provider, accountId, model },
      { ...next, accountId: nextAccountId },
    );
    if (change)
      await Promise.all([
        chat ? patchChat(change.chat, chat.id) : undefined,
        setChatSettings(projectId ? "project" : "host", change.settings),
      ]);
    return true;
  }

  return {
    providers: catalog?.providers ?? [],
    providerOptions,
    provider,
    model,
    accountId: effectiveAccountId,
    accountsFor: (target: string) => accounts(target)?.items ?? [],
    accountFor,
    summary,
    choose,
    chatInput: () => createChatInput(settings, projectId, auth.providers),
  };
}
