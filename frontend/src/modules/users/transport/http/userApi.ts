import { requestJson } from "@/core/transport/http/apiRequest.ts";
import type {
  User,
  UserRole,
  HarnessAssignments,
} from "@/modules/users/models/user.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const userApi = {
  assignments: () =>
    requestJson<HarnessAssignments>("GET", API_ROUTES.users.accounts),
  assign: (email: string, revision: number, keys: string[]) =>
    requestJson<HarnessAssignments>("PUT", API_ROUTES.users.accounts, {
      email,
      revision,
      keys,
    }),
  list: () => requestJson<User[]>("GET", API_ROUTES.users.collection),
  add: (input: { email: string; role: UserRole }) =>
    requestJson<User>("POST", API_ROUTES.users.collection, input),
  remove: (email: string) =>
    requestJson<{ ok: boolean }>("DELETE", API_ROUTES.users.item(email)),
  setRole: (email: string, role: UserRole) =>
    requestJson<User>("PUT", API_ROUTES.users.role(email), { role }),
};
