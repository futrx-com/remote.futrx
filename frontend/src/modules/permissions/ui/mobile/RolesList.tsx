import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useState } from "react";
import type {
  RbacBinding,
  RbacDefinition,
  RbacRole,
  RbacRoleInput,
} from "@/modules/permissions/models/rbac.ts";
import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor.ts";
import {
  INERT_PERMISSION_LABEL,
  PERMISSIONS_EMPTY_COPY,
} from "@/modules/permissions/constants/permissions.ts";
import { DeleteRoleModal } from "@/modules/permissions/ui/mobile/DeleteRoleModal.tsx";
import {
  PermissionBadge,
  PermissionsRow,
} from "@/modules/permissions/ui/mobile/PermissionsPrimitives.tsx";
import { RoleFormModal } from "@/modules/permissions/ui/mobile/RoleFormModal.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { RemoveButton } from "@/core/ui/mobile/RemoveButton.tsx";
import { Section } from "@/core/ui/mobile/Section.tsx";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";
import { Ico } from "@/core/ui/mobile/Ico";

type RoleModal =
  | { kind: "create" }
  | { kind: "edit"; role: RbacRole }
  | { kind: "delete"; role: RbacRole };

export function RolesList({
  roles,
  bindings,
  definitions,
  grantAll,
  loading,
  onCreate,
  onUpdate,
  onDelete,
}: {
  roles: RbacRole[];
  bindings: RbacBinding[];
  definitions: RbacDefinition[];
  grantAll: boolean;
  loading: boolean;
  onCreate: (input: RbacRoleInput) => Promise<void>;
  onUpdate: (id: string, input: RbacRoleInput) => Promise<void>;
  onDelete: (id: string, unbind: boolean) => Promise<void>;
}) {
  const { plural } = useTextFormat();
  const { branches } = usePermissionEditor();

  const [modal, setModal] = useState<RoleModal | null>(null);
  const close = () => setModal(null);

  return (
    <Section
      padded
      title="Roles"
      description="Named sets of allow and deny rules that can be bound to users."
      loading={loading}
      action={
        <Button
          onClick={() => setModal({ kind: "create" })}
          className="h-9 w-9 flex-none items-center justify-center rounded-control text-ink-300"
          label="Create role"
        >
          <Ico name="Plus" className="h-4 w-4" />
        </Button>
      }
    >
      {roles.length === 0 ? (
        <EmptyState text={PERMISSIONS_EMPTY_COPY.roles} compact />
      ) : (
        roles.map((role) => (
          <PermissionsRow key={role.id}>
            <Span className="truncate text-[12.5px] text-ink-50">
              {role.name}
            </Span>
            <PermissionBadge tone="neutral">
              {`${role.rules.length} ${plural(role.rules.length, "rule")}`}
            </PermissionBadge>
            {branches.inertRules(definitions, role.rules).length > 0 && (
              <PermissionBadge tone="neutral">
                {INERT_PERMISSION_LABEL}
              </PermissionBadge>
            )}
            <Div className="ml-auto flex items-center gap-1">
              <Button
                onClick={() => setModal({ kind: "edit", role })}
                className="h-7 items-center justify-center rounded px-2 text-[11px] text-ink-300"
              >
                edit
              </Button>
              <RemoveButton
                onClick={() => setModal({ kind: "delete", role })}
                label={`Delete ${role.name}`}
                title="Delete"
              />
            </Div>
          </PermissionsRow>
        ))
      )}
      {modal?.kind === "create" && (
        <RoleFormModal
          roles={roles}
          definitions={definitions}
          grantAll={grantAll}
          onSubmit={onCreate}
          onClose={close}
        />
      )}
      {modal?.kind === "edit" && (
        <RoleFormModal
          role={modal.role}
          roles={roles}
          definitions={definitions}
          grantAll={grantAll}
          onSubmit={(input) => onUpdate(modal.role.id, input)}
          onClose={close}
        />
      )}
      {modal?.kind === "delete" && (
        <DeleteRoleModal
          role={modal.role}
          bindingCount={
            bindings.filter((binding) => binding.roleId === modal.role.id)
              .length
          }
          onDelete={(unbind) => onDelete(modal.role.id, unbind)}
          onClose={close}
        />
      )}
    </Section>
  );
}
