import { searchWorkspace as transportSearchWorkspace } from "@/modules/workspace/transport/http/web/workspaceSearchApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const searchWorkspace: typeof transportSearchWorkspace = (...args) =>
  transportSearchWorkspace(...args);
