export interface AuthSession {
  authenticated: boolean;
  claimed: boolean;
  localAdminConfigured: boolean;
  googleOAuthEnabled: boolean;
  googleClientId: string;
  adminEmail: string;
  email: string;
  isAdmin: boolean;
  isRegistered: boolean;
}

export interface AuthState extends AuthSession {
  loading: boolean;
  refresh: () => Promise<void>;
}

type AgentAuthMode =
  "managed-code" | "managed-device" | "managed-api-key" | "external" | "none";

/** How one provider's login stands, as the settings row draws it. */
export type AgentAuthStatusKind =
  "no-auth" | "authenticated" | "external" | "unconfigured";

export interface AgentAuthLoginSnapshot {
  active: boolean;
  url?: string;
  awaitingCode?: boolean;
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
}

export interface AgentAuthAccount {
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

export interface AgentAuthProvider {
  provider: string;
  label: string;
  default?: boolean;
  executionScopes: Array<"host" | "project">;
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
  error: string | null;
  starting: Readonly<Record<string, boolean>>;
  actionErrors: Readonly<Record<string, string>>;
  startCodeLogin: (provider: string) => Promise<void>;
  submitCode: (provider: string, code: string) => Promise<void>;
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

export interface AuthContextValue {
  auth: AuthState;
  agentAuth: HarnessAuthRegistryState;
  appAuthOk: boolean;
  providerAuthChecked: boolean;
  providerAuthenticated: boolean;
  gateOpen: boolean;
}
