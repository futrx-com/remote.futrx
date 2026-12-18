import { endpoint } from "@/core/transport/http/mobile/remoteConnection";
import { serverOrigin } from "@/core/transport/http/mobile/serverOrigin";

export function webSocketUrl(path: `/${string}`): string {
  return endpoint(serverOrigin.get(), path).replace(/^http/, "ws");
}
