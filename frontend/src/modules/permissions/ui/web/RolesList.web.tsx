import { useTextFormat } from "@/core/hooks/web/useTextFormat.web.ts";
import { useState } from "preact/hooks";
import type {
  RbacBinding,
  RbacDefinition,
  RbacRole,
  RbacRoleInput,
} from "@/modules/permissions/models/web/rbac.web.ts";
import { usePermissionEditor } from "@/modules/permissions/hooks/web/usePermissionEditor.web.ts";
import {
  INERT_PERMISSION_LABEL,
  PERMISSIONS_EMPTY_COPY,
} from "@/modules/permissions/constants/web/permissions.web.ts";
import { DeleteRoleModal } from "@/modules/permissions/ui/web/DeleteRoleModal.web.tsx";
import {
  PermissionBadge,
  PermissionsRow,
} from "@/modules/permissions/ui/web/PermissionsPrimitives.web.tsx";
import { RoleFormModal } from "@/modules/permissions/ui/web/RoleFormModal.web.tsx";
import { RemoveButton } from "@/core/ui/web/RemoveButton.web.tsx";
import { Section } from "@/core/ui/web/Section.web.tsx";
import { EmptyState } from "@/core/ui/web/EmptyState.web.tsx";
import { Plus } from "@/core/ui/web/icons.web.tsx";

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
        <button
          type="button"
          onClick={() => setModal({ kind: "create" })}
          class="grid h-9 w-9 flex-none place-items-center rounded-control text-ink-300 transition-colors hover:bg-tint-strong hover:text-ink-50"
          aria-label="Create role"
          title="Create role"
        >
          <Plus class="h-4 w-4" aria-hidden="true" />
        </button>
      }
    >
      {roles.length === 0 ? (
        <EmptyState text={PERMISSIONS_EMPTY_COPY.roles} compact />
      ) : (
        roles.map((role) => (
          <PermissionsRow key={role.id}>
            <span
              class="text-[12.5px] text-ink-50 truncate"
              title={role.description || role.name}
            >
              {role.name}
            </span>
            <PermissionBadge tone="neutral">
              {`${role.rules.length} ${plural(role.rules.length, "rule")}`}
            </PermissionBadge>
            {branches.inertRules(definitions, role.rules).length > 0 && (
              <PermissionBadge tone="neutral">
                {INERT_PERMISSION_LABEL}
              </PermissionBadge>
            )}
            <div class="ml-auto flex items-center gap-1">
              <button
                type="button"
                onClick={() => setModal({ kind: "edit", role })}
                class="h-7 px-2 rounded text-[11px] text-ink-300 hover:text-ink-100 hover:bg-tint-strong disabled:opacity-50"
              >
                edit
              </button>
              <RemoveButton
                onClick={() => setModal({ kind: "delete", role })}
                label={`Delete ${role.name}`}
                title="Delete"
              />
            </div>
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
