import { sendHttpRequest } from "@/core/transport/http/mobile/http";
import type { HttpMethod } from "@/core/transport/http/mobile/http";
import { ApiError } from "@/core/errors/apiError.ts";

// An expired session surfaces as an ApiError with status 401; the workspace
// hook disconnects on it, where the web build reloads the page instead.
export async function requestJson<T>(
  method: HttpMethod,
  url: string,
  body?: unknown,
): Promise<T> {
  const response = await sendHttpRequest(method, url, body);
  if (!response.ok) {
    let message = `Remote request failed (${response.status}).`;
    try {
      message = (await response.json()).error || message;
    } catch {}
    throw new ApiError(message, response.status);
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}
