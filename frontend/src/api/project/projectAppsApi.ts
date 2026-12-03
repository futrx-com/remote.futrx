import { requestJson } from "@/api/apiRequest.ts";
import type { ContainerApp } from "@/models/project.ts";
import { API_ROUTES } from "@/config/routes.ts";

export const projectAppsApi = {
  listApps: (id: string) =>
    requestJson<ContainerApp[]>("GET", API_ROUTES.projects.apps(id)),
};
