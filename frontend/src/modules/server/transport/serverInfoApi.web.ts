import { API_ROUTES } from "@/core/constants/routes.ts";
import type { ServerInfo } from "@/modules/server/models/serverInfo.ts";
import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";

export const serverInfoApi = {
  fetch: () => requestJson<ServerInfo>("GET", API_ROUTES.serverInfo),
};
