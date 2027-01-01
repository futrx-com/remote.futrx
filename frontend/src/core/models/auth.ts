type AgentAuthMode =
  "managed-code" | "managed-device" | "managed-api-key" | "external" | "none";

/** How one provider's login stands, as the settings row draws it. */
export type AgentAuthStatusKind =
  "no-auth" | "authenticated" | "external" | "unconfigured";

export interface AgentAuthLoginSnapshot {
  active: boolean;
  url?: string;
  awaitingCode?: boolean;
  planPrompt?: { id: string; plans: string[] };
  userCode?: string;
  startedAt?: number;
  expiresAt?: number;
  completed?: boolean;
  error?: string;
}

export interface AgentAuthSnapshot {
  authenticated: boolean;
  warning?: string;
  login: AgentAuthLoginSnapshot;
  accounts?: AgentAuthAccountsSnapshot;
  assignmentRevision?: number;
  managedAuthenticated?: boolean;
  managedAccounts?: AgentAuthAccountsSnapshot;
}

export interface AgentAuthAccount {
  modelProvider?: string;
  id: string;
  label: string;
  email?: string;
  planType?: string;
  validatedAt?: string;
  active: boolean;
}

export interface AgentAuthAccountsSnapshot {
  defaultAllowed?: boolean;
  defaultOnly?: boolean;
  activeAccountId?: string;
  items: AgentAuthAccount[];
}

/** Set on a harness that runs one CLI (its family, such as Claude Code)
 *  against another vendor's models, such as MiniMax's. */
export interface AgentPairing {
  family: string;
  familyLabel: string;
  vendor: string;
}

/** What to know about the usage-limit resets a provider gives its plans. It has
 *  a link when they are used at the provider instead of in Remote. */
export interface LimitResetGuide {
  note: string;
  url?: string;
  label?: string;
}

/** The paired harnesses of one CLI family, in catalog order. */
export interface PairedHarnessFamily {
  family: string;
  familyLabel: string;
  providers: AgentAuthProvider[];
}

export interface AgentAuthProvider {
  provider: string;
  label: string;
  default?: boolean;
  executionScopes: Array<"host" | "project">;
  pairing?: AgentPairing;
  limitResetGuide?: LimitResetGuide;
  authentication: {
    mode: AgentAuthMode;
    instructions?: string;
    satisfiesAccessGate: boolean;
    apiKey?: {
      createUrl: string;
      createLabel: string;
      credentialLabel: string;
    };
  };
  status: AgentAuthSnapshot;
}

export interface AgentAuthCatalog {
  providers: AgentAuthProvider[];
}

export interface HarnessAuthRegistryState {
  providers: AgentAuthProvider[];
  loading: boolean;
  checked: boolean;
  gateReady: boolean;
  assignmentsSaved: (revision: number) => void;
  error: string | null;
  starting: Readonly<Record<string, boolean>>;
  actionErrors: Readonly<Record<string, string>>;
  startCodeLogin: (provider: string) => Promise<void>;
  submitCode: (provider: string, code: string) => Promise<void>;
  submitPlan: (
    provider: string,
    promptId: string,
    number: number,
  ) => Promise<void>;
  cancelCodeLogin: (provider: string) => Promise<void>;
  startDeviceLogin: (provider: string) => Promise<void>;
  saveAPIKey: (
    provider: string,
    apiKey: string,
    label?: string,
    accountId?: string,
  ) => Promise<boolean>;
  deleteAPIKey: (provider: string) => Promise<boolean>;
  importAccount: (provider: string, label: string) => Promise<boolean>;
  startAccountLogin: (
    provider: string,
    label: string,
    accountId?: string,
  ) => Promise<boolean>;
  activateAccount: (provider: string, accountId: string) => Promise<boolean>;
  deleteAccount: (provider: string, accountId: string) => Promise<boolean>;
}
