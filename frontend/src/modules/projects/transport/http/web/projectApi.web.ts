import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import { projectAccessApi } from "@/modules/projects/transport/http/web/projectAccessApi.web.ts";
import { projectAppsApi } from "@/modules/applications/transport/http/web/projectAppsApi.web.ts";
import { projectApplicationsApi } from "@/modules/applications/transport/http/web/projectApplicationsApi.web.ts";
import { projectContainerApi } from "@/modules/projects/transport/http/web/projectContainerApi.web.ts";
import { projectSecretsApi } from "@/modules/projects/transport/http/web/projectSecretsApi.web.ts";
import { projectSharesApi } from "@/modules/projects/transport/http/web/projectSharesApi.web.ts";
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
