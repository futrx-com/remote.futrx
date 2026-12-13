import { useEffect, useMemo } from "preact/hooks";
import type {
  ChatMode,
  ChatProvider,
  ReasoningEffort,
  ServiceTier,
} from "@/modules/chat/models/chat.ts";
import { agentCapabilityState } from "@/modules/chat/services/agentCapabilityState.ts";
import { harnessAuthRegistryService } from "@/core/services/harnessAuthRegistryService.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useAgentCapabilities } from "@/modules/chat/hooks/useAgentCapabilities.ts";

interface CapabilityPreferenceActions {
  changeMode: (
    mode: ChatMode,
    modelPreset?: string,
    reasoningPreset?: string,
  ) => void;
  changeReasoningEffort: (reasoningEffort: ReasoningEffort) => void;
  changeServiceTier: (serviceTier: ServiceTier) => void;
}

export function useComposerAgentCapabilities({
  projectId,
  provider,
  model,
  mode,
  reasoningEffort,
  serviceTier,
  actions,
}: {
  projectId?: string;
  provider: ChatProvider;
  model: string;
  mode: ChatMode;
  reasoningEffort: ReasoningEffort;
  serviceTier: ServiceTier;
  actions: CapabilityPreferenceActions;
}) {
  const { agentAuth, providerAuthChecked } = useAuthContext();
  const capabilities = useAgentCapabilities(projectId);

  const unavailableProviders = useMemo(() => {
    const unavailable: Partial<Record<ChatProvider, string>> =
      harnessAuthRegistryService.unavailableReasons(
        agentAuth.providers,
        providerAuthChecked,
      );
    for (const item of capabilities.catalog?.providers ?? []) {
      if (item.unavailableReason) {
        unavailable[item.provider] = item.unavailableReason;
      }
    }
    return unavailable;
  }, [agentAuth.providers, providerAuthChecked, capabilities.catalog]);

  const listedProviders = useMemo(
    () => harnessAuthRegistryService.listedProviders(agentAuth.providers),
    [agentAuth.providers],
  );

  // resolve() builds fresh arrays every call, so computing it inline gave the
  // correction effect below new modeOptions/reasoningEffortOptions identities
  // on every render — and that effect writes to the server. Memoize on the
  // inputs so the effect runs when the capabilities actually change.
  const state = useMemo(
    () =>
      agentCapabilityState.resolve(
        capabilities.catalog,
        provider,
        model,
        capabilities.loading,
        unavailableProviders,
        listedProviders,
      ),
    [
      capabilities.catalog,
      provider,
      model,
      capabilities.loading,
      unavailableProviders,
      listedProviders,
    ],
  );

  useEffect(() => {
    const corrections = agentCapabilityState.corrections(state, {
      mode,
      reasoningEffort,
      serviceTier,
    });
    if (corrections.reasoningEffort !== undefined) {
      actions.changeReasoningEffort(corrections.reasoningEffort);
    }
    if (corrections.serviceTier !== undefined) {
      actions.changeServiceTier(corrections.serviceTier);
    }
    if (corrections.mode !== undefined) {
      actions.changeMode(corrections.mode);
    }
  }, [
    state.modeOptions,
    mode,
    model,
    reasoningEffort,
    serviceTier,
    state.providerCapabilities,
    state.reasoningEffortOptions,
    state.serviceTierOptions,
  ]);

  return {
    ...state,
    loading: capabilities.loading,
    refreshing: capabilities.refreshing,
    error: capabilities.error,
    refresh: capabilities.refresh,
  };
}
