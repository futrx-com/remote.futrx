import { workspaceApi } from "@/modules/workspace/transport/socket/web/workspaceApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const workspaceService = {
  subscribe: workspaceApi.subscribe.bind(workspaceApi),
};

export function createWorkspaceSubscription(_origin?: string) {
  return workspaceService.subscribe;
}
