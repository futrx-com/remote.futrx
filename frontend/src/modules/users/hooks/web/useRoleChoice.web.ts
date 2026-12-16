import {
  decodeRoleChoice,
  encodeRoleChoice,
  appliesMemberRole,
  boundCustomRoles,
} from "@/modules/users/services/web/roleChoice.web.ts";
export type { RoleChoice } from "@/modules/users/services/web/roleChoice.web.ts";

const roleChoice = {
  decodeRoleChoice,
  encodeRoleChoice,
  appliesMemberRole,
  boundCustomRoles,
};

export function useRoleChoice() {
  return roleChoice;
}
