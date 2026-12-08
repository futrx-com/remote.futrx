import { requestJson } from "@/core/transport/http/apiRequest.ts";
import type { ProjectSecret } from "@/modules/projects/models/project.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const projectSecretsApi = {
  listSecrets: (id: string) =>
    requestJson<ProjectSecret[]>("GET", API_ROUTES.projects.secrets(id)),

  setSecret: (id: string, key: string, value: string) =>
    requestJson<ProjectSecret>("PUT", API_ROUTES.projects.secret(id, key), {
      value,
    }),

  deleteSecret: (id: string, key: string) =>
    requestJson<{ ok: boolean }>(
      "DELETE",
      API_ROUTES.projects.secret(id, key)
    ),
};
