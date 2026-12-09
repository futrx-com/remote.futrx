import type { ChatProvider } from "@/modules/chat/models/chat.ts";

import type {
  AgentProviderCapabilities,
  HarnessCapabilityOption,
} from "@/core/models/harnessCapabilities.ts";

export interface ComposerModelOption {
  value: string;
  label: string;
  sub: string;
}

export interface ComposerProviderOption {
  value: ChatProvider;
  label: string;
  disabled?: boolean;
  disabledReason?: string;
  models: ComposerModelOption[];
}

/** The composer's view of what the selected agent can do: which providers
 *  and models to offer, and which options the selected model supports. */
export interface ComposerCapabilityState {
  providerCapabilities?: AgentProviderCapabilities;
  providerOptions: ComposerProviderOption[];
  modelOptions: ComposerModelOption[];
  reasoningEffortOptions: HarnessCapabilityOption[];
  serviceTierOptions: HarnessCapabilityOption[];
  modeOptions: HarnessCapabilityOption[];
  supportsExecutionPolicies: boolean;
}

export interface CapabilityPreferenceSelection {
  mode: string;
  reasoningEffort: string;
  serviceTier: string;
}

export interface CapabilityPreferenceCorrection {
  mode?: string;
  reasoningEffort?: string;
  serviceTier?: string;
}
