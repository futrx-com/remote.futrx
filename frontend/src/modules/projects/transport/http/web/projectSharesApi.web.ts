import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import type {
  CreatedProjectShare,
  ProjectShare,
} from "@/modules/projects/models/project.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const projectSharesApi = {
  listShares: (id: string) =>
    requestJson<ProjectShare[]>("GET", API_ROUTES.projects.shares(id)),

  createShare: (
    id: string,
    body: { port: number; ttlHours: number; label?: string },
  ) =>
    requestJson<CreatedProjectShare>(
      "POST",
      API_ROUTES.projects.shares(id),
      body,
    ),

  revokeShare: (id: string, shareId: string) =>
    requestJson<{ ok: boolean }>(
      "DELETE",
      API_ROUTES.projects.share(id, shareId),
    ),
};
