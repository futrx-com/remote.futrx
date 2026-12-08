import { requestJson } from "@/core/transport/http/apiRequest.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type { HarnessCapabilitiesCatalog } from "@/modules/harnesses/models/harnessCapabilities.ts";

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
