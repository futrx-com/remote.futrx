import { userApi } from "@/modules/users/transport/userApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const userService = {
  assignments: userApi.assignments.bind(userApi),
  assign: userApi.assign.bind(userApi),
  add: userApi.add.bind(userApi),
  list: userApi.list.bind(userApi),
  remove: userApi.remove.bind(userApi),
  setOwnName: userApi.setOwnName.bind(userApi),
  setRole: userApi.setRole.bind(userApi),
};
