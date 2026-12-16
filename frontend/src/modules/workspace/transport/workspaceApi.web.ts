import { subscribeToJsonMessages } from "@/core/transport/socket/web/jsonMessageSubscription.web.ts";
import type { WorkspaceMessage } from "@/modules/workspace/models/workspace.ts";
import { WEB_SOCKET_ROUTES } from "@/core/constants/routes.ts";

export const workspaceApi = {
  subscribe: (onMessage: (message: WorkspaceMessage) => void) =>
    subscribeToJsonMessages(WEB_SOCKET_ROUTES.workspace, onMessage),
};
