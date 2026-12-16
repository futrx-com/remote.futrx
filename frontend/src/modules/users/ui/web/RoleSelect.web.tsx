import { useRoleChoice } from "@/modules/users/hooks/web/useRoleChoice.web.ts";
import type { RoleChoice } from "@/modules/users/hooks/web/useRoleChoice.web.ts";
import type { RbacRole } from "@/modules/permissions/models/web/rbac.web.ts";
import {
  ADMIN_ROLE_ID,
  MEMBER_ROLE_ID,
  USER_ROLES,
} from "@/modules/users/constants/web/user-roles.web.ts";
import { Select } from "@/core/ui/web/Select.web.tsx";

// Lists every base role and every custom role known to the system.
export function RoleSelect({
  value,
  customRoles,
  boundRoleIds,
  disabled,
  ariaLabel,
  title,
  class: className,
  wrapperClass = "w-full",
  onSelect,
}: {
  value: RoleChoice;
  customRoles: RbacRole[];
  boundRoleIds?: ReadonlySet<string>;
  disabled?: boolean;
  ariaLabel: string;
  title?: string;
  class: string;
  wrapperClass?: string;
  onSelect: (choice: RoleChoice) => void;
}) {
  const { encodeRoleChoice, decodeRoleChoice } = useRoleChoice();

  const hasMemberRole = customRoles.some((role) => role.id === MEMBER_ROLE_ID);
  const selectableRoles = customRoles.filter(
    (role) => role.id !== ADMIN_ROLE_ID && role.id !== MEMBER_ROLE_ID,
  );
  return (
    <Select
      value={encodeRoleChoice(value)}
      disabled={disabled}
      onChange={(choice) => onSelect(decodeRoleChoice(choice))}
      ariaLabel={ariaLabel}
      title={title}
      class={className}
      wrapperClass={wrapperClass}
      placeholder="Select role"
      groups={[
        {
          label: "Base roles",
          options: [
            ...(hasMemberRole
              ? [
                  {
                    value: encodeRoleChoice({ kind: "base", role: "" }),
                    label: "member",
                  },
                ]
              : []),
            ...USER_ROLES.map((role) => ({
              value: encodeRoleChoice({ kind: "base", role }),
              label: role,
            })),
          ],
        },
        ...(selectableRoles.length > 0
          ? [
              {
                label: "Custom roles",
                options: selectableRoles.map((role) => ({
                  value: encodeRoleChoice({ kind: "custom", roleId: role.id }),
                  label: `${role.name}${boundRoleIds?.has(role.id) ? " ✓" : ""}`,
                  disabled: boundRoleIds?.has(role.id),
                })),
              },
            ]
          : []),
      ]}
    />
  );
}
