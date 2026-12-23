import { subscribeToJsonMessages } from "@/core/transport/socket/jsonMessageSubscription.ts";
import type { WorkspaceMessage } from "@/modules/workspace/models/workspace.ts";
import { WEB_SOCKET_ROUTES } from "@/core/constants/routes.ts";

export const workspaceApi = {
  subscribe: (
    onMessage: (message: WorkspaceMessage) => void,
    onConnection?: (connected: boolean) => void,
  ) =>
    subscribeToJsonMessages(
      WEB_SOCKET_ROUTES.workspace,
      onMessage,
      onConnection,
    ),
};
