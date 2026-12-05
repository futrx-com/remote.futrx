import { subscribeToJsonMessages } from "@/core/api/jsonMessageSubscription.ts";
import type { WorkspaceMessage } from "@/modules/workspace/models/workspace.ts";
import { WEB_SOCKET_ROUTES } from "@/core/config/routes.ts";

export const workspaceApi = {
  subscribe: (onMessage: (message: WorkspaceMessage) => void) =>
    subscribeToJsonMessages(WEB_SOCKET_ROUTES.workspace, onMessage),
};
