import { API_ROUTES } from "@/config/routes.ts";
import type { ServerInfo } from "@/models/serverInfo.ts";
import { requestJson } from "@/api/apiRequest.ts";

export const serverInfoApi = {
  fetch: () => requestJson<ServerInfo>("GET", API_ROUTES.serverInfo),
};
