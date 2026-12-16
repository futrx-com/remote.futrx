import { createWorkspaceSubscriptionApi } from "@/modules/workspace/transport/socket/mobile/workspaceApi";
import type { SubscribeToWorkspace } from "@/modules/workspace/models/workspace";

export function createWorkspaceSubscription(origin = ""): SubscribeToWorkspace {
  return createWorkspaceSubscriptionApi(origin);
}
