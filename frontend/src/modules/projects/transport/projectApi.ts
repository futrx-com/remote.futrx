import { requestJson } from "@/core/transport/http/apiRequest";
import { projectAccessApi } from "@/modules/projects/transport/projectAccessApi.ts";
import { projectAppsApi } from "@/modules/applications/transport/projectAppsApi.ts";
import { projectApplicationsApi } from "@/modules/applications/transport/projectApplicationsApi.ts";
import { projectContainerApi } from "@/modules/projects/transport/projectContainerApi.ts";
import { projectSecretsApi } from "@/modules/projects/transport/projectSecretsApi.ts";
import { projectSharesApi } from "@/modules/projects/transport/projectSharesApi.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const projectApi = {
  list: () => requestJson<ProjectMeta[]>("GET", API_ROUTES.projects.collection),
  create: (name: string) =>
    requestJson<ProjectMeta>("POST", API_ROUTES.projects.collection, { name }),
  fetch: (id: string) =>
    requestJson<ProjectMeta>("GET", API_ROUTES.projects.item(id)),
  update: (id: string, body: { name?: string }) =>
    requestJson<ProjectMeta>("PATCH", API_ROUTES.projects.item(id), body),
  reorder: (ids: string[]) =>
    requestJson<ProjectMeta[]>("POST", API_ROUTES.projects.reorder, { ids }),
  delete: (id: string) =>
    requestJson<{ ok: boolean }>("DELETE", API_ROUTES.projects.item(id)),
  ...projectContainerApi,
  ...projectAppsApi,
  ...projectApplicationsApi,
  ...projectSecretsApi,
  ...projectSharesApi,
  ...projectAccessApi,
};
