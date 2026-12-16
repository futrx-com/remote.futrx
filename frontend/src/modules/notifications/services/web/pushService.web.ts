import { pushApi } from "@/modules/notifications/transport/http/web/pushApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const pushService = {
  config: pushApi.config.bind(pushApi),
  test: pushApi.test.bind(pushApi),
};
