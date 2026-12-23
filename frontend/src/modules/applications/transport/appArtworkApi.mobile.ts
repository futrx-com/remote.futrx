import { sendHttpRequest } from "@/core/transport/http/http.mobile";

/** Fetches an application's artwork as the raw response. */
export const appArtworkApi = {
  get: (path: string) => sendHttpRequest("GET", path),
};
