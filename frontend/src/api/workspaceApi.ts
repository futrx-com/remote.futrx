import { subscribeToJsonMessages } from "@/transport/jsonMessageSubscription.ts";
import type { WorkspaceMessage } from "@/types/workspaceApi.ts";
import { WEB_SOCKET_ROUTES } from "@/config/routes.ts";

export const workspaceApi = {
  subscribe: (onMessage: (message: WorkspaceMessage) => void) =>
    subscribeToJsonMessages(WEB_SOCKET_ROUTES.workspace, onMessage),
};
