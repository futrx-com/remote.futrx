import { endpoint } from "@/core/transport/http/remoteConnection.mobile";
import { serverOrigin } from "@/core/transport/http/serverOrigin.mobile";

export function webSocketUrl(path: `/${string}`): string {
  return endpoint(serverOrigin.get(), path).replace(/^http/, "ws");
}
