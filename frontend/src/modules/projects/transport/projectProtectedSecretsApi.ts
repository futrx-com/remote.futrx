import { requestJson } from "@/core/transport/http/apiRequest";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  ProtectedSecret,
  ProtectedSecretInput,
} from "@/modules/projects/models/protectedSecret.ts";

export const projectProtectedSecretsApi = {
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
