import { harnessAuthRegistryService } from "@/core/services/harnessAuthRegistryService";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import { textFormatService } from "@/core/services/textFormatService.ts";

import type { HarnessCapabilitiesCatalog } from "@/core/models/harnessCapabilities.ts";
import type {
  CapabilityPreferenceCorrection,
  CapabilityPreferenceSelection,
  ComposerCapabilityState,
  ComposerProviderOption,
} from "@/modules/harnesses/models/web/harnessCapabilities.web.ts";
import type { ChatProvider } from "@/modules/chat/models/chat.ts";

// Resolves the composer's view of what the selected agent can do: which
// providers and models to offer, and which of the saved preferences the live
// catalog still supports.
class AgentCapabilityState {
  /** Why each agent cannot be picked: its login, or what the catalog says. */
  unavailableProviders(
    authProviders: AgentAuthProvider[],
    authChecked: boolean,
    catalog: HarnessCapabilitiesCatalog | null,
  ): Partial<Record<ChatProvider, string>> {
    const unavailable: Partial<Record<ChatProvider, string>> =
      harnessAuthRegistryService.unavailableReasons(authProviders, authChecked);
    for (const item of catalog?.providers ?? []) {
      if (item.unavailableReason) {
        unavailable[item.provider] = item.unavailableReason;
      }
    }
    return unavailable;
  }

  resolve(
    catalog: HarnessCapabilitiesCatalog | null,
    provider: ChatProvider,
    model: string,
    loading: boolean,
    unavailableProviders: Partial<Record<ChatProvider, string>> = {},
    listedProviders?: ReadonlySet<string>,
  ): ComposerCapabilityState {
    const providerCapabilities = catalog?.providers.find(
      (item) => item.provider === provider,
    );
    // A paired harness, such as "MiniMax (Claude)", is offered once it has a
    // saved key, and always while the chat uses it.
    const offered =
      catalog?.providers.filter(
        (item) =>
          !item.pairing ||
          item.provider === provider ||
          !listedProviders ||
          listedProviders.has(item.provider),
      ) ?? [];
    const discoveredProviderOptions = offered.map((item) => ({
      value: item.provider,
      label: item.label,
      disabled: !!unavailableProviders[item.provider],
      disabledReason: unavailableProviders[item.provider],
      models: item.models.map((modelItem) => ({
        value: modelItem.id,
        label: modelItem.label,
        sub: this.modelSubtitle(modelItem),
      })),
    }));
    const savedProviderFallback: ComposerProviderOption = {
      value: provider,
      label: this.providerLabel(provider),
      disabled: !!unavailableProviders[provider],
      disabledReason: unavailableProviders[provider],
      models: loading
        ? []
        : [
            {
              value: model,
              label: model || "Auto",
              sub: "current selection",
            },
          ],
    };
    const providerOptions: ComposerProviderOption[] =
      discoveredProviderOptions.some((option) => option.value === provider)
        ? discoveredProviderOptions
        : [...discoveredProviderOptions, savedProviderFallback];
    const modelOptions =
      providerOptions.find((option) => option.value === provider)?.models ?? [];
    const selectedModel =
      providerCapabilities?.models.find((item) => item.id === model) ??
      providerCapabilities?.models.find((item) => item.id === "");
    return {
      providerCapabilities,
      providerOptions,
      modelOptions,
      reasoningEffortOptions: selectedModel?.reasoningEfforts ?? [],
      serviceTierOptions: selectedModel?.serviceTiers ?? [],
      modeOptions: providerCapabilities?.modes ?? [],
      supportsExecutionPolicies:
        providerCapabilities?.features?.executionPolicies === true,
    };
  }

  corrections(
    state: ComposerCapabilityState,
    selection: CapabilityPreferenceSelection,
  ): CapabilityPreferenceCorrection {
    const capabilities = state.providerCapabilities;
    if (!capabilities || capabilities.source !== "live") return {};

    const correction: CapabilityPreferenceCorrection = {};
    if (
      selection.reasoningEffort &&
      !state.reasoningEffortOptions.some(
        (option) => option.value === selection.reasoningEffort,
      )
    ) {
      correction.reasoningEffort = "";
    }
    if (
      selection.serviceTier &&
      !state.serviceTierOptions.some(
        (option) => option.value === selection.serviceTier,
      )
    ) {
      correction.serviceTier = "";
    }
    if (
      selection.mode &&
      !state.modeOptions.some((option) => option.value === selection.mode)
    ) {
      const replacement = this.supportedMode(state, capabilities.defaultMode);
      if (replacement !== undefined) correction.mode = replacement;
    }
    return correction;
  }

  // A replacement the provider actually offers, or undefined when it offers
  // nothing usable. The correction has to satisfy the same check that produced
  // it: naming a mode outside modeOptions leaves the selection invalid, so the
  // next pass corrects it again, and the composer never settles.
  //
  // Effort and tier cannot loop this way — they correct to "", which the
  // `selection.x &&` guard treats as nothing to correct.
  private supportedMode(
    state: ComposerCapabilityState,
    defaultMode: string | undefined,
  ): string | undefined {
    const offers = (value: string | undefined) =>
      value !== undefined &&
      state.modeOptions.some((option) => option.value === value);
    if (offers(defaultMode)) return defaultMode;
    return state.modeOptions[0]?.value;
  }

  private providerLabel(provider: string): string {
    return provider ? textFormatService.capitalize(provider) : "Agent";
  }

  private modelSubtitle(model: {
    description?: string;
    contextWindowTokens?: number;
    providerDefault?: boolean;
    multiAgentVersion?: string;
    inputModalities?: string[];
  }): string {
    const metadata = [
      model.contextWindowTokens
        ? `${model.contextWindowTokens.toLocaleString()} token context`
        : "",
      model.multiAgentVersion ? `multi-agent ${model.multiAgentVersion}` : "",
      model.inputModalities?.length ? model.inputModalities.join(" + ") : "",
    ]
      .filter(Boolean)
      .join(" · ");
    return [
      model.description ||
        (model.providerDefault ? "provider default" : "available model"),
      metadata,
    ]
      .filter(Boolean)
      .join(" · ");
  }
}

export const agentCapabilityState = new AgentCapabilityState();
