import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type { HarnessCapabilitiesCatalog } from "@/core/models/harnessCapabilities.ts";

export const capabilitiesApi = {
  list: (projectId?: string, options: { refresh?: boolean } = {}) => {
    const params = new URLSearchParams();
    if (projectId) params.set("projectId", projectId);
    if (options.refresh) params.set("refresh", "1");
    return requestJson<HarnessCapabilitiesCatalog>(
      "GET",
      API_ROUTES.agentCapabilities(params.toString()),
    );
  },
};
