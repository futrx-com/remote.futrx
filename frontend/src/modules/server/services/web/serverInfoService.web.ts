import { serverInfoApi } from "@/modules/server/transport/http/web/serverInfoApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const serverInfoService = {
  fetch: serverInfoApi.fetch.bind(serverInfoApi),
};
