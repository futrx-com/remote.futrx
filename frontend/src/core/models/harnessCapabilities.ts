import type { AgentPairing } from "@/core/models/auth.ts";

export interface HarnessCapabilityOption {
  value: string;
  label: string;
  description?: string;
  model?: string;
  reasoningEffort?: string;
  raw?: unknown;
}

interface AgentModelCapability {
  contextWindowTokens?: number;
  id: string;
  label: string;
  description?: string;
  providerDefault?: boolean;
  reasoningEfforts: HarnessCapabilityOption[];
  defaultReasoningEffort?: string;
  serviceTiers: HarnessCapabilityOption[];
  defaultServiceTier?: string;
  inputModalities?: string[];
  supportsPersonality?: boolean;
  multiAgentVersion?: string;
  hidden?: boolean;
  modelSpecialty?: string;
  upgrade?: string;
  upgradeInfo?: unknown;
  availabilityNux?: unknown;
  raw?: unknown;
}

export interface AgentProviderCapabilities {
  provider: string;
  label: string;
  default?: boolean;
  executionScopes?: Array<"host" | "project">;
  authentication?: {
    mode:
      | "managed-code"
      | "managed-device"
      | "managed-api-key"
      | "external"
      | "none";
    instructions?: string;
    satisfiesAccessGate: boolean;
    apiKey?: {
      createUrl: string;
      createLabel: string;
      credentialLabel: string;
    };
  };
  pairing?: AgentPairing;
  features?: {
    sessions: { resume: boolean; fork: boolean };
    skills: "none" | "slash-command" | "dollar-mention" | "instructions";
    applicationTools: boolean;
    executionPolicies: boolean;
    streamingPresentation?: "blocks" | "tokens";
  };
  version?: string;
  source: "live" | "fallback";
  warning?: string;
  refreshPending?: boolean;
  unavailableReason?: string;
  models: AgentModelCapability[];
  modes: HarnessCapabilityOption[];
  defaultMode?: string;
}

export interface HarnessCapabilitiesCatalog {
  providers: AgentProviderCapabilities[];
}

/** What one browser currently knows about a catalog scope. */
export interface HarnessCapabilityCatalogSnapshot {
  catalog: HarnessCapabilitiesCatalog | null;
  loading: boolean;
  refreshing: boolean;
  error: string;
}

/** A scope some part of the app is currently watching. */
export interface ObservedHarnessCapabilityScope {
  /** Normalized, matching the user half of the scope's key. */
  userId: string;
  /** Empty for the host scope, matching the project half of the key. */
  projectId: string;
  observers: number;
  retryTimer?: ReturnType<typeof setTimeout>;
}

export type HarnessCapabilityCatalogRequester = (
  projectId?: string,
  options?: { refresh?: boolean },
) => Promise<HarnessCapabilitiesCatalog>;

export interface HarnessCapabilityCatalogLoadOptions {
  force?: boolean;
}

export interface HarnessCapabilityCatalogStoreState {
  scopes: ReadonlyMap<string, HarnessCapabilityCatalogSnapshot>;
}

export interface HarnessCapabilityCatalogStoreActions {
  observe: (userId: string, projectId?: string) => () => void;
  load: (
    userId: string,
    projectId?: string,
    options?: HarnessCapabilityCatalogLoadOptions,
  ) => Promise<HarnessCapabilitiesCatalog>;
  invalidateUser: (userId: string) => void;
  removeProject: (userId: string, projectId: string) => void;
}
