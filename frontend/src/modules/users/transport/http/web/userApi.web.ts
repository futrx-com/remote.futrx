import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import type { User, UserRole } from "@/modules/users/models/web/user.web.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const userApi = {
  list: () => requestJson<User[]>("GET", API_ROUTES.users.collection),
  add: (input: { email: string; role: UserRole }) =>
    requestJson<User>("POST", API_ROUTES.users.collection, input),
  remove: (email: string) =>
    requestJson<{ ok: boolean }>("DELETE", API_ROUTES.users.item(email)),
  setRole: (email: string, role: UserRole) =>
    requestJson<User>("PUT", API_ROUTES.users.role(email), { role }),
};
