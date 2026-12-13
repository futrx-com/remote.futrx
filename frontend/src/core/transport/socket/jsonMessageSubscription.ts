import { ReconnectingJsonWebSocket } from "@/core/transport/socket/reconnectingJsonSocket.ts";
import { webSocketUrl } from "@/core/transport/socket/webSocketUrl.ts";
import type { ApplicationPath } from "@/core/constants/routes.ts";

export function subscribeToJsonMessages<TMessage>(
  path: ApplicationPath,
  onMessage: (message: TMessage) => void,
): () => void {
  const connection = new ReconnectingJsonWebSocket<TMessage>({
    resolveUrl: () => webSocketUrl(path),
    onMessage,
  });
  connection.start();
  return () => connection.stop();
}
