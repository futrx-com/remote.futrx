import { ReconnectingJsonWebSocket } from "@/core/api/reconnectingJsonSocket.ts";
import { webSocketUrl } from "@/core/api/webSocketUrl.ts";
import type { ApplicationPath } from "@/core/config/routes.ts";

export function subscribeToJsonMessages<TMessage>(
  path: ApplicationPath,
  onMessage: (message: TMessage) => void
): () => void {
  const connection = new ReconnectingJsonWebSocket<TMessage>({
    resolveUrl: () => webSocketUrl(path),
    onMessage,
  });
  connection.start();
  return () => connection.stop();
}
