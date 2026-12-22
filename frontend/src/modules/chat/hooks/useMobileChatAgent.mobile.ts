import {
  APPROVAL_POLICY_OPTIONS,
  SANDBOX_POLICY_OPTIONS,
} from "@/modules/chat/constants/chat";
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
    : { ...defaults, accountId: draft.accountId ?? "" };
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
  const capabilities = agentCapabilityState.resolve(
    catalog,
    provider,
    model,
    loading,
    unavailable,
    harnessAuthRegistryService.listedProviders(auth.providers),
  );

  const { providerOptions, modelOptions } = capabilities;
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

  type ExecutionPatch = Pick<
    UpdateChatInput,
    | "mode"
    | "model"
    | "reasoningEffort"
    | "serviceTier"
    | "approvalPolicy"
    | "sandboxPolicy"
  >;
  async function changeExecution(patch: ExecutionPatch) {
    await Promise.all([
      chat ? patchChat(patch, chat.id) : undefined,
      setChatSettings(projectId ? "project" : "host", patch),
    ]);
  }
  function setting<T extends string>(
    label: string,
    selected: T,
    options: readonly {
      value: T;
      label: string;
      shortLabel?: string;
      description?: string;
      details?: readonly string[];
    }[],
    patch: (value: T) => ExecutionPatch,
  ) {
    const choice =
      options.find((option) => option.value === selected) ?? options[0];
    return {
      label,
      summary: choice?.shortLabel || choice?.label || "Auto",
      options: options.map((option) => ({
        ...option,
        selected: option === choice,
        choose: () => changeExecution(patch(option.value)),
      })),
    };
  }
  const executionSettings = [
    setting(
      "Thinking",
      current.reasoningEffort,
      capabilities.reasoningEffortOptions,
      (reasoningEffort) => ({ reasoningEffort }),
    ),
    setting(
      "Speed",
      current.serviceTier,
      capabilities.serviceTierOptions,
      (serviceTier) => ({ serviceTier }),
    ),
    setting("Mode", current.mode, capabilities.modeOptions, (mode) => {
      const preset = capabilities.modeOptions.find(
        (option) => option.value === mode,
      );
      return {
        mode,
        ...(preset?.model ? { model: preset.model } : {}),
        ...(preset?.reasoningEffort
          ? { reasoningEffort: preset.reasoningEffort }
          : {}),
      };
    }),
    setting(
      "Approvals",
      current.approvalPolicy,
      capabilities.supportsExecutionPolicies ? APPROVAL_POLICY_OPTIONS : [],
      (approvalPolicy) => ({ approvalPolicy }),
    ),
    setting(
      "Sandbox",
      current.sandboxPolicy,
      capabilities.supportsExecutionPolicies ? SANDBOX_POLICY_OPTIONS : [],
      (sandboxPolicy) => ({ sandboxPolicy }),
    ),
  ].filter(
    (setting) => setting.options.length > (setting.label === "Mode" ? 1 : 0),
  );

  return {
    modelLabel:
      modelOptions.find((option) => option.value === model)?.label ||
      model ||
      "Auto",
    executionSettings,
    skillsEnabled:
      capabilities.providerCapabilities?.features?.skills !== "none",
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
