import { requestJson } from "@/core/transport/http/apiRequest.ts";
import type { AgentBrowserInfo } from "@/modules/projects/models/project.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const agentBrowserApi = {
  fetchAgentBrowserStatus: (id: string) =>
    requestJson<AgentBrowserInfo>(
      "GET",
      API_ROUTES.projects.agentBrowser(id)
    ),

  startAgentBrowser: (id: string) =>
    requestJson<AgentBrowserInfo>(
      "POST",
      API_ROUTES.projects.startAgentBrowser(id),
      {}
    ),

  stopAgentBrowser: (id: string, scope?: "view") =>
    requestJson<AgentBrowserInfo | { status: "stopped" }>(
      "DELETE",
      API_ROUTES.projects.agentBrowser(id, scope)
    ),
};
