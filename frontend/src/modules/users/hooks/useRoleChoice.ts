import {
  decodeRoleChoice,
  encodeRoleChoice,
  appliesMemberRole,
  boundCustomRoles,
} from "@/modules/users/services/roleChoice.ts";
export type { RoleChoice } from "@/modules/users/services/roleChoice.ts";

const roleChoice = {
  decodeRoleChoice,
  encodeRoleChoice,
  appliesMemberRole,
  boundCustomRoles,
};

export function useRoleChoice() {
  return roleChoice;
}
