import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import type { ContainerApp } from "@/modules/projects/models/project.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const projectAppsApi = {
  listApps: (id: string) =>
    requestJson<ContainerApp[]>("GET", API_ROUTES.projects.apps(id)),
};
