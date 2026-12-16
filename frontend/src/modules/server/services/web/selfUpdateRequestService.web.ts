import { selfUpdateApi } from "@/modules/server/transport/http/web/selfUpdateApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const selfUpdateRequestService = {
  apply: selfUpdateApi.apply.bind(selfUpdateApi),
  check: selfUpdateApi.check.bind(selfUpdateApi),
  releaseNotes: selfUpdateApi.releaseNotes.bind(selfUpdateApi),
  status: selfUpdateApi.status.bind(selfUpdateApi),
};
