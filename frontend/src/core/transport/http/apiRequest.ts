import { sendHttpRequest } from "@/core/transport/http/http.ts";
import type { HttpMethod } from "@/core/transport/http/http.ts";
import { API_RESPONSE_STATUS } from "@/core/constants/api.ts";
import { ApiError } from "@/core/transport/http/apiError.ts";

export async function requestJson<T>(
  method: HttpMethod,
  url: string,
  body?: unknown
): Promise<T> {
  const response = await sendHttpRequest(method, url, body);
  if (response.status === API_RESPONSE_STATUS.unauthorized) {
    location.reload();
    return new Promise<T>(() => {});
  }
  if (!response.ok) {
    let msg = `${response.status}`;
    try {
      msg = (await response.json()).error || msg;
    } catch {}
    throw new ApiError(msg, response.status);
  }
  if (response.status === API_RESPONSE_STATUS.noContent) return undefined as T;
  return response.json() as Promise<T>;
}
