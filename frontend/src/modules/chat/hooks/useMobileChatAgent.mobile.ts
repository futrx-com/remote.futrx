import { useEffect, useMemo, useState } from "react";
import type { AgentAuthProvider } from "@/core/models/auth";
import type { HarnessCapabilitiesCatalog } from "@/core/models/harnessCapabilities";
import { API_ROUTES } from "@/core/constants/routes";
import { request } from "@/core/services/mobile/mobileRemoteService";
import {
  accountsForProvider,
  canUseAccount,
  resolveProviderAccountId,
} from "@/core/services/harnessAccountSelectionService";
import { harnessAuthRegistryService } from "@/core/services/harnessAuthRegistryService";
import { agentCapabilityState } from "@/modules/chat/services/agentCapabilityState";
import { chatPreferenceState } from "@/modules/chat/services/chatPreferenceState";
import { createChatInput } from "@/modules/chat/services/createChatInput";
import type { ChatMeta, UpdateChatInput } from "@/modules/chat/models/chat";
import type { UserSettings } from "@/modules/settings/models/settings";
import { normalizeUserSettings } from "@/modules/settings/services/userSettingsNormalizer";

interface MobileChatAgentOptions {
  origin: string;
  /** The open chat; undefined while drafting a new one. */
  chat?: ChatMeta;
  loadedMeta: ChatMeta | null;
  projectId?: string;
  running: boolean;
  settings: UserSettings;
  setSettings: (settings: UserSettings) => void;
  patchChat: (patch: UpdateChatInput, id: string) => Promise<void>;
  onError: (reason: unknown) => void;
}

/**
 * The provider, account and model of the open or drafted chat. The rules are
 * the web composer's; this hook only feeds them from the chosen server.
 */
export function useMobileChatAgent({
  origin,
  chat,
  loadedMeta,
  projectId,
  running,
  settings,
  setSettings,
  patchChat,
  onError,
}: MobileChatAgentOptions) {
  const [catalog, setCatalog] = useState<HarnessCapabilitiesCatalog | null>(
    null,
  );
  const [loading, setLoading] = useState(true);
  const [auth, setAuth] = useState<{
    providers: AgentAuthProvider[];
    checked: boolean;
  }>({ providers: [], checked: false });

  useEffect(() => {
    let live = true;
    request<{ providers: AgentAuthProvider[] }>(origin, "/api/agent-auth")
      .then((data) => {
        if (live) setAuth({ providers: data.providers ?? [], checked: true });
      })
      .catch(onError);
    return () => {
      live = false;
    };
  }, [origin]);

  useEffect(() => {
    let live = true;
    setLoading(true);
    request<HarnessCapabilitiesCatalog>(
      origin,
      "/api/agent-capabilities" +
        (projectId ? "?projectId=" + encodeURIComponent(projectId) : ""),
    )
      .then((data) => {
        if (live) setCatalog({ ...data, providers: data.providers ?? [] });
      })
      .catch((reason) => {
        if (live) onError(reason);
      })
      .finally(() => {
        if (live) setLoading(false);
      });
    return () => {
      live = false;
    };
  }, [origin, projectId]);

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
    [auth, catalog],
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

  async function saveSettings(patch: Partial<UserSettings["chat"]>) {
    const key = projectId ? "projectChat" : "chat";
    const previous = settings;
    setSettings({ ...settings, [key]: { ...settings[key], ...patch } });
    try {
      const saved = await request<UserSettings>(
        origin,
        API_ROUTES.settings,
        "PATCH",
        { [key]: patch },
      );
      setSettings(normalizeUserSettings(saved));
    } catch (reason) {
      setSettings(previous);
      throw reason;
    }
  }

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
        saveSettings(change.settings),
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
