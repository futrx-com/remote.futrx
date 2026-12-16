import { requestJson } from "@/core/transport/http/apiRequest.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type { Overrides, RunSettings } from "../../models/options.ts";

export const harnessOptionsApi = {
  load: (id: string) =>
    requestJson<RunSettings>("GET", API_ROUTES.harnessOptions(id)),
  save: (id: string, values: Overrides) =>
    requestJson<void>("PUT", API_ROUTES.harnessOptions(id), values),
};
