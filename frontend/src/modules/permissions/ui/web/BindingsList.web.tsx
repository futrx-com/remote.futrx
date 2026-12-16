import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type {
  RbacBinding,
  RbacBindingInput,
  RbacBindingTarget,
  RbacDefinition,
  RbacRole,
} from "@/modules/permissions/models/web/rbac.web.ts";
import { useConfirm } from "@/core/hooks/web/useConfirm.web.ts";
import { AddBindingForm } from "@/modules/permissions/ui/web/AddBindingForm.web.tsx";
import { PERMISSIONS_EMPTY_COPY } from "@/modules/permissions/constants/web/permissions.web.ts";
import {
  PermissionBadge,
  PermissionsRow,
  ScopeBadge,
} from "@/modules/permissions/ui/web/PermissionsPrimitives.web.tsx";
import { RemoveButton } from "@/core/ui/web/RemoveButton.web.tsx";
import { Section } from "@/core/ui/web/Section.web.tsx";
import { EmptyState } from "@/core/ui/web/EmptyState.web.tsx";

export function BindingsList({
  bindings,
  roles,
  definitions,
  projects,
  loading,
  onAdd,
  onRemove,
}: {
  bindings: RbacBinding[];
  roles: RbacRole[];
  definitions: RbacDefinition[];
  projects: ProjectMeta[];
  loading: boolean;
  onAdd: (input: RbacBindingInput) => Promise<void>;
  onRemove: (target: RbacBindingTarget) => Promise<void>;
}) {
  const confirm = useConfirm();
  const roleName = (id: string) =>
    roles.find((role) => role.id === id)?.name ?? id;

  const remove = async (binding: RbacBinding) => {
    await confirm({
      title: "Unbind role",
      description: "The user loses what this role grants immediately.",
      message: `${binding.userEmail} — ${roleName(binding.roleId)} will be unbound.`,
      confirmLabel: "Unbind",
      pendingLabel: "Unbinding…",
      tone: "danger",
      action: () =>
        onRemove({
          roleId: binding.roleId,
          userEmail: binding.userEmail,
          scope: binding.scope,
        }),
    });
  };

  return (
    <Section
      padded
      title="Role bindings"
      description="Roles bound to a user at a platform or project scope."
      loading={loading}
    >
      <AddBindingForm
        roles={roles}
        definitions={definitions}
        projects={projects}
        onAdd={onAdd}
      />
      {bindings.length === 0 ? (
        <EmptyState text={PERMISSIONS_EMPTY_COPY.bindings} compact />
      ) : (
        bindings.map((binding) => (
          <PermissionsRow key={binding.id}>
            <span
              class="text-[12.5px] text-ink-50 truncate"
              title={binding.userEmail}
            >
              {binding.userEmail}
            </span>
            <PermissionBadge tone="highlight">
              {roleName(binding.roleId)}
            </PermissionBadge>
            <ScopeBadge scope={binding.scope} />
            <div class="ml-auto flex items-center gap-1">
              <RemoveButton
                onClick={() => void remove(binding)}
                label="Unbind role"
                title="Remove"
              />
            </div>
          </PermissionsRow>
        ))
      )}
    </Section>
  );
}
