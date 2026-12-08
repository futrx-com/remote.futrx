import { agentBrowserApi } from "@/modules/chat/transport/http/agentBrowserApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const agentBrowserService = {
  fetchAgentBrowserStatus:
    agentBrowserApi.fetchAgentBrowserStatus.bind(agentBrowserApi),
  startAgentBrowser: agentBrowserApi.startAgentBrowser.bind(agentBrowserApi),
  stopAgentBrowser: agentBrowserApi.stopAgentBrowser.bind(agentBrowserApi),
};
