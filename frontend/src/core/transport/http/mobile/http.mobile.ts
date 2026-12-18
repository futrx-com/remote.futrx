import { endpoint } from "@/core/transport/http/mobile/remoteConnection";
import { serverOrigin } from "@/core/transport/http/mobile/serverOrigin";

export type HttpMethod = "DELETE" | "GET" | "PATCH" | "POST" | "PUT";

export async function sendHttpRequest(
  method: HttpMethod,
  url: string,
  body?: unknown,
  init?: RequestInit,
): Promise<Response> {
  const headers = new Headers(init?.headers);
  let payload: BodyInit | undefined;

  if (body instanceof FormData) {
    payload = body;
  } else if (body !== undefined) {
    headers.set("Content-Type", "application/json");
    payload = JSON.stringify(body);
  }

  return fetch(endpoint(serverOrigin.get(), url), {
    ...init,
    method,
    headers,
    body: payload,
    credentials: "include",
    redirect: url === "/auth/logout" ? "follow" : "error",
  });
}
