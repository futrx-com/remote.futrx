import type { AgentCapabilityCatalogSnapshot } from "../models/agentCapabilities";

export const EMPTY_AGENT_CAPABILITY_CATALOG_SNAPSHOT: AgentCapabilityCatalogSnapshot = {
  catalog: null,
  loading: false,
  refreshing: false,
  error: "",
};
