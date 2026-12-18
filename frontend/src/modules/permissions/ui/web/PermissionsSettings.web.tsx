import { usePermissionsView } from "@/modules/permissions/hooks/usePermissionsView.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type { PermissionsController } from "@/modules/permissions/hooks/usePermissionAdministration.ts";

import { AlertCircle, Loader } from "@/core/ui/web/icons.web.tsx";
import { AssignmentsList } from "@/modules/permissions/ui/web/AssignmentsList.web.tsx";
import { BindingsList } from "@/modules/permissions/ui/web/BindingsList.web.tsx";
import { DefinitionsList } from "@/modules/permissions/ui/web/DefinitionsList.web.tsx";
import { RolesList } from "@/modules/permissions/ui/web/RolesList.web.tsx";

export function PermissionsSettings({
  permissions,
  projects,
}: {
  permissions: PermissionsController;
  projects: ProjectMeta[];
}) {
  const { permissionsViewState } = usePermissionsView();

  const { loading, loaded, error, definitions, roles, assignments, bindings } =
    permissions;
  const view = permissionsViewState({ loading, error, loaded });

  if (view === "loading") {
    return (
      <div className="flex items-center gap-2 text-[13px] text-ink-300">
        <Loader className="w-4 h-4 animate-spin" /> Loading permissions…
      </div>
    );
  }

  if (view === "error") {
    return (
      <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
        <AlertCircle className="w-4 h-4 mt-0.5 flex-none text-accent-red" />
        <div className="text-accent-red break-words">{error}</div>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <RolesList
        roles={roles}
        bindings={bindings}
        definitions={definitions}
        grantAll
        loading={loading}
        onCreate={permissions.createRole}
        onUpdate={permissions.updateRole}
        onDelete={permissions.deleteRole}
      />
      <AssignmentsList
        assignments={assignments}
        definitions={definitions}
        projects={projects}
        loading={loading}
        onAdd={permissions.addAssignment}
        onRemove={permissions.removeAssignment}
      />
      <BindingsList
        bindings={bindings}
        roles={roles}
        definitions={definitions}
        projects={projects}
        loading={loading}
        onAdd={permissions.addBinding}
        onRemove={permissions.removeBinding}
      />
      <DefinitionsList definitions={definitions} />
    </div>
  );
}
