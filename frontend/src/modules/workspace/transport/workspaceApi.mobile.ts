import { WEB_SOCKET_ROUTES } from "@/core/constants/routes";
import { subscribe } from "@/core/transport/http/mobile/remoteConnection";
import type {
  SubscribeToWorkspace,
  WorkspaceMessage,
} from "@/modules/workspace/models/workspace";

export function createWorkspaceSubscriptionApi(
  origin: string,
): SubscribeToWorkspace {
  return (onMessage, onConnection) =>
    subscribe<WorkspaceMessage>(
      origin,
      () => WEB_SOCKET_ROUTES.workspace,
      onMessage,
      (socket) => onConnection?.(socket !== null),
    );
}
