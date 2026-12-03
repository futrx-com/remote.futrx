import { ReconnectingJsonWebSocket } from "@/transport/reconnectingJsonSocket.ts";
import { webSocketUrl } from "@/transport/webSocketUrl.ts";
import type { ApplicationPath } from "@/types/transport.ts";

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
