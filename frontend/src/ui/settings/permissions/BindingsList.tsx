import type { ProjectMeta } from "@/models/project.ts";
import type { RbacBinding, RbacBindingInput, RbacBindingTarget, RbacDefinition, RbacRole } from "@/models/rbac.ts";
import { useConfirm } from "@/state/context/ConfirmContext.ts";
import { AddBindingForm } from "@/ui/settings/permissions/AddBindingForm.tsx";
import { PERMISSIONS_EMPTY_COPY } from "@/config/constants/permissions.ts";
import { Empty } from "@/ui/projects/project-containers/ProjectContainerPrimitives.tsx";
import { PermissionBadge, PermissionsRow, PermissionsSection, ScopeBadge } from "@/ui/settings/permissions/PermissionsPrimitives.tsx";
import { RemoveButton } from "@/ui/primitives/RemoveButton.tsx";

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
  const roleName = (id: string) => roles.find((role) => role.id === id)?.name ?? id;

  const remove = async (binding: RbacBinding) => {
    await confirm({
      title: "Unbind role",
      description: "The user loses what this role grants immediately.",
      message: `${binding.userEmail} — ${roleName(binding.roleId)} will be unbound.`,
      confirmLabel: "Unbind",
      pendingLabel: "Unbinding…",
      tone: "danger",
      action: () =>
        onRemove({ roleId: binding.roleId, userEmail: binding.userEmail, scope: binding.scope }),
    });
  };

  return (
    <PermissionsSection
      title="Role bindings"
      description="Roles bound to a user at a platform or project scope."
      loading={loading}
    >
      <AddBindingForm roles={roles} definitions={definitions} projects={projects} onAdd={onAdd} />
      {bindings.length === 0 ? (
        <Empty text={PERMISSIONS_EMPTY_COPY.bindings} compact />
      ) : (
        bindings.map((binding) => (
          <PermissionsRow key={binding.id}>
            <span class="text-[12.5px] text-ink-50 truncate" title={binding.userEmail}>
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
    </PermissionsSection>
  );
}
