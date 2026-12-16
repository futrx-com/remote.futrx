import { agentQuotaApi } from "@/modules/usage/transport/http/web/agentQuotaApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const agentQuotaService = {
  list: agentQuotaApi.list.bind(agentQuotaApi),
};
