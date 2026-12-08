import { requestJson } from "@/core/transport/http/apiRequest.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  SelfUpdateReleaseNotes,
  SelfUpdateStatus,
} from "@/modules/server/models/selfUpdate.ts";

export const selfUpdateApi = {
  status: () =>
    requestJson<SelfUpdateStatus>("GET", API_ROUTES.selfUpdate.status),
  releaseNotes: (tag: string) =>
    requestJson<SelfUpdateReleaseNotes>(
      "GET",
      API_ROUTES.selfUpdate.releaseNotes(tag),
    ),
  check: () =>
    requestJson<SelfUpdateStatus>("POST", API_ROUTES.selfUpdate.check),
  apply: (tag?: string) =>
    requestJson<SelfUpdateStatus>(
      "POST",
      API_ROUTES.selfUpdate.apply,
      tag ? { tag } : {},
    ),
};
