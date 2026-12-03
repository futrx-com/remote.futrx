import { requestJson } from "@/api/apiRequest.ts";
import { projectAccessApi } from "@/api/project/projectAccessApi.ts";
import { projectAppsApi } from "@/api/project/projectAppsApi.ts";
import { projectApplicationsApi } from "@/api/project/projectApplicationsApi.ts";
import { projectContainerApi } from "@/api/project/projectContainerApi.ts";
import { projectSecretsApi } from "@/api/project/projectSecretsApi.ts";
import { projectSharesApi } from "@/api/project/projectSharesApi.ts";
import type { ProjectMeta } from "@/models/project.ts";
import { API_ROUTES } from "@/config/routes.ts";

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
