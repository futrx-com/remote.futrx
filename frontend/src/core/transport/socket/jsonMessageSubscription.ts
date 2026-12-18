import { ReconnectingJsonWebSocket } from "@/core/transport/socket/reconnectingJsonSocket.ts";
import { webSocketUrl } from "@/core/transport/socket/webSocketUrl";
import type { ApplicationPath } from "@/core/constants/routes.ts";

export function subscribeToJsonMessages<TMessage>(
  path: ApplicationPath,
  onMessage: (message: TMessage) => void,
  onConnection?: (connected: boolean) => void,
): () => void {
  const connection = new ReconnectingJsonWebSocket<TMessage>({
    resolveUrl: () => webSocketUrl(path),
    onMessage,
    onOpen: () => onConnection?.(true),
    onClose: () => onConnection?.(false),
  });
  connection.start();
  return () => connection.stop();
}
