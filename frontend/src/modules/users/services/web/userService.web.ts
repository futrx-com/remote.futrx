import { userApi } from "@/modules/users/transport/http/web/userApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const userService = {
  add: userApi.add.bind(userApi),
  list: userApi.list.bind(userApi),
  remove: userApi.remove.bind(userApi),
  setRole: userApi.setRole.bind(userApi),
};
