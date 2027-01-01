import { requestJson } from "@/core/transport/http/apiRequest";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  LimitResetsResponse,
  UseLimitResetRequest,
  UseLimitResetResponse,
} from "@/modules/usage/models/limitResets.ts";

export const limitResetsApi = {
  list: () =>
    requestJson<LimitResetsResponse>("GET", API_ROUTES.agentLimitResets),
  use: (request: UseLimitResetRequest) =>
    requestJson<UseLimitResetResponse>(
      "POST",
      API_ROUTES.agentLimitResets,
      request,
    ),
};
