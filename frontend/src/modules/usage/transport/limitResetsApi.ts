import { requestJson } from "@/core/transport/http/apiRequest";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  LimitResetsResponse,
  UseLimitResetRequest,
  UseLimitResetResponse,
} from "@/modules/usage/models/limitResets.ts";

export const limitResetsApi = {
  /** Lists the resets. `fresh` asks the providers again when their last answer
   *  is over a minute old, instead of an hour. */
  list: (fresh: boolean) =>
    requestJson<LimitResetsResponse>(
      "GET",
      API_ROUTES.agentLimitResets + (fresh ? "?fresh=true" : ""),
    ),
  use: (request: UseLimitResetRequest) =>
    requestJson<UseLimitResetResponse>(
      "POST",
      API_ROUTES.agentLimitResets,
      request,
    ),
};
