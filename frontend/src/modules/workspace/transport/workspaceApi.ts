import { subscribeToJsonMessages } from "@/core/transport/socket/jsonMessageSubscription.ts";
import type { WorkspaceMessage } from "@/modules/workspace/models/workspace.ts";
import { WEB_SOCKET_ROUTES } from "@/core/constants/routes.ts";
import { desktopBridge } from "@/core/transport/shell/desktopBridge.ts";

export const workspaceApi = {
  subscribe: (
    onMessage: (message: WorkspaceMessage) => void,
    onConnection?: (connected: boolean) => void,
  ) =>
    subscribeToJsonMessages(
      // The desktop app asks for alerts on the same socket.
      desktopBridge.available
        ? `${WEB_SOCKET_ROUTES.workspace}?notifications=1`
        : WEB_SOCKET_ROUTES.workspace,
      onMessage,
      onConnection,
    ),
};
