import { requestJson } from "@/core/transport/http/apiRequest";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  ProtectedSecret,
  ProtectedSecretInput,
  VariableReviewProject,
} from "@/modules/projects/models/protectedSecret.ts";

export const projectProtectedSecretsApi = {
  /** Projects with variables set before the vault was available. */
  listVariableReviewProjects: async (): Promise<VariableReviewProject[]> =>
    (
      await requestJson<{ projects: VariableReviewProject[] | null }>(
        "GET",
        API_ROUTES.variableReview,
      )
    ).projects ?? [],

  /** Closes the notice about them for the signed-in user, for good. */
  dismissVariableReview: () =>
    requestJson<{ ok: boolean }>("DELETE", API_ROUTES.variableReview),

  // Go sends an empty list as null.
  listProtectedSecrets: async (id: string): Promise<ProtectedSecret[]> =>
    (await requestJson<ProtectedSecret[] | null>(
      "GET",
      API_ROUTES.projects.protectedSecrets(id),
    )) ?? [],

  setProtectedSecret: (id: string, key: string, input: ProtectedSecretInput) =>
    requestJson<ProtectedSecret>(
      "PUT",
      API_ROUTES.projects.protectedSecret(id, key),
      input,
    ),

  deleteProtectedSecret: (id: string, key: string) =>
    requestJson<{ ok: boolean }>(
      "DELETE",
      API_ROUTES.projects.protectedSecret(id, key),
    ),
};
