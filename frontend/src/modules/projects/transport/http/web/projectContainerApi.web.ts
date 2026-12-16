import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import type {
  ContainerLimits,
  ProjectMeta,
} from "@/modules/projects/models/project.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import {
  normalizeProjectContainerInfo,
  type ProjectContainerInfoPayload,
} from "@/modules/projects/transport/http/web/projectContainerInfo.web.ts";

export const projectContainerApi = {
  start: (id: string) =>
    requestJson<ProjectMeta>("POST", API_ROUTES.projects.start(id), {}),

  stop: (id: string) =>
    requestJson<ProjectMeta>("POST", API_ROUTES.projects.stop(id), {}),

  restart: (id: string) =>
    requestJson<ProjectMeta>("POST", API_ROUTES.projects.restart(id), {}),

  fetchContainerInfo: (id: string) =>
    requestJson<ProjectContainerInfoPayload>(
      "GET",
      API_ROUTES.projects.container(id),
    ).then(normalizeProjectContainerInfo),

  setContainerLimits: (id: string, limits: ContainerLimits) =>
    requestJson<ProjectContainerInfoPayload>(
      "PUT",
      API_ROUTES.projects.limits(id),
      limits,
    ).then(normalizeProjectContainerInfo),

  repairNetwork: (id: string) =>
    requestJson<ProjectContainerInfoPayload>(
      "POST",
      API_ROUTES.projects.repairNetwork(id),
      {},
    ).then(normalizeProjectContainerInfo),
};
