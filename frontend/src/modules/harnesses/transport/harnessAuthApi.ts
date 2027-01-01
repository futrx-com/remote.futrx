import { requestJson } from "@/core/transport/http/apiRequest";
import { API_ROUTES, WEB_SOCKET_ROUTES } from "@/core/constants/routes.ts";
import type {
  AgentAuthCatalog,
  AgentAuthLoginSnapshot,
  AgentAuthSnapshot,
} from "@/core/models/auth.ts";
import { subscribeToJsonMessages } from "@/core/transport/socket/jsonMessageSubscription.ts";

interface CodeLoginStart {
  url: string;
  resumed?: boolean;
}

interface DeviceLoginStart {
  active: boolean;
  verificationUri?: string;
  userCode?: string;
  startedAt?: number;
  expiresAt?: number;
  completed?: boolean;
  error?: string;
}

export const harnessAuthApi = {
  fetchCatalog: () =>
    requestJson<AgentAuthCatalog>("GET", API_ROUTES.agentAuth.catalog),

  startCodeLogin: (provider: string) =>
    requestJson<CodeLoginStart>(
      "POST",
      API_ROUTES.agentAuth.startCodeLogin(provider),
      {},
    ),

  submitCode: (provider: string, code: string) =>
    requestJson<{ success: boolean; login?: AgentAuthLoginSnapshot }>(
      "POST",
      API_ROUTES.agentAuth.submitCode(provider),
      { code },
    ),

  submitPlan: (provider: string, promptId: string, number: number) =>
    requestJson<AgentAuthSnapshot>(
      "POST",
      API_ROUTES.agentAuth.submitPlan(provider),
      { promptId, number },
    ),

  cancelCodeLogin: (provider: string) =>
    requestJson<{ ok: boolean }>(
      "POST",
      API_ROUTES.agentAuth.cancelCodeLogin(provider),
      {},
    ),

  startDeviceLogin: async (
    provider: string,
  ): Promise<AgentAuthLoginSnapshot> => {
    const login = await requestJson<DeviceLoginStart>(
      "POST",
      API_ROUTES.agentAuth.startDeviceLogin(provider),
      {},
    );
    return {
      active: login.active,
      url: login.verificationUri,
      userCode: login.userCode,
      startedAt: login.startedAt,
      expiresAt: login.expiresAt,
      completed: login.completed,
      error: login.error,
    };
  },

  saveAPIKey: (
    provider: string,
    apiKey: string,
    label?: string,
    accountId?: string,
  ) =>
    requestJson<AgentAuthSnapshot>(
      "POST",
      API_ROUTES.agentAuth.apiKey(provider),
      { apiKey, label, accountId },
    ),

  deleteAPIKey: (provider: string) =>
    requestJson<AgentAuthSnapshot>(
      "DELETE",
      API_ROUTES.agentAuth.apiKey(provider),
    ),

  importAccount: (provider: string, label: string) =>
    requestJson<AgentAuthSnapshot>(
      "POST",
      API_ROUTES.agentAuth.importAccount(provider),
      { label },
    ),

  startAccountLogin: (provider: string, label: string, accountId?: string) =>
    requestJson<AgentAuthLoginSnapshot>(
      "POST",
      API_ROUTES.agentAuth.startAccountLogin(provider),
      { label, accountId },
    ),

  activateAccount: (provider: string, accountId: string) =>
    requestJson<AgentAuthSnapshot>(
      "POST",
      API_ROUTES.agentAuth.activateAccount(provider),
      { accountId },
    ),

  deleteAccount: (provider: string, accountId: string) =>
    requestJson<AgentAuthSnapshot>(
      "DELETE",
      API_ROUTES.agentAuth.accounts(provider),
      { accountId },
    ),

  subscribe: (
    provider: string,
    onStatus: (status: AgentAuthSnapshot) => void,
  ) =>
    subscribeToJsonMessages(
      WEB_SOCKET_ROUTES.agentAuthStatus(provider),
      onStatus,
    ),
};
